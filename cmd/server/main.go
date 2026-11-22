package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Amanyd/backend/internal/config"
	"github.com/Amanyd/backend/internal/handler"
	minioinfra "github.com/Amanyd/backend/internal/infra/minio"
	natsinfra "github.com/Amanyd/backend/internal/infra/nats"
	"github.com/Amanyd/backend/internal/infra/postgres"
	"github.com/Amanyd/backend/internal/infra/postgres/gen"
	"github.com/Amanyd/backend/internal/infra/postgres/migrations"
	raginfra "github.com/Amanyd/backend/internal/infra/rag"
	redisinfra "github.com/Amanyd/backend/internal/infra/redis"
	tusinfra "github.com/Amanyd/backend/internal/infra/tus"
	"github.com/Amanyd/backend/internal/service"
	"github.com/Amanyd/backend/internal/worker"
	"github.com/Amanyd/backend/pkg/logger"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic("load config: " + err.Error())
	}

	log := logger.NewLogger(cfg.Log.Level)
	defer log.Sync()

	// Postgres
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DB.DatabaseURL)
	if err != nil {
		log.Fatal("postgres connect", zap.Error(err))
	}
	defer pool.Close()
	log.Info("postgres connected")

	runMigrations(cfg.DB.DatabaseURL, log)

	// Redis
	rdb := redisinfra.NewRedisClient(cfg.Redis)
	defer rdb.Close()
	log.Info("redis connected")

	// NATS
	js, nc, err := natsinfra.NewJetStream(cfg.NATS)
	if err != nil {
		log.Fatal("nats connect", zap.Error(err))
	}
	defer nc.Drain()
	log.Info("nats connected")

	// MinIO
	minioClient, err := minioinfra.NewMinIOClient(cfg.MinIO)
	if err != nil {
		log.Fatal("minio connect", zap.Error(err))
	}
	log.Info("minio connected")

	// Repositories
	userRepo := postgres.NewUserRepo(pool)
	courseRepo := postgres.NewCourseRepo(pool)
	lessonRepo := postgres.NewLessonRepo(pool)
	fileRepo := postgres.NewFileRepo(pool)
	quizRepo := postgres.NewQuizRepo(pool)
	syllabusRepo := postgres.NewSyllabusRepo(pool)
	chatRepo := postgres.NewChatRepo(pool)
	analyticsRepo := postgres.NewAnalyticsRepo(pool)
	progressRepo := postgres.NewProgressRepo(gen.New(pool))
	figureRepo := postgres.NewFigureRepo(pool)

	// Infra adapters
	storage := minioinfra.NewStorage(minioClient, cfg.MinIO.MinIOBucket)
	queue := natsinfra.NewPublisher(js)
	ragClient := raginfra.NewRAGClient(cfg.RAG.RAGBaseUrl, cfg.RAG.RAGInternalToken)
	cache := redisinfra.NewCache(rdb)
	rateLimiter := redisinfra.NewRateLimiter(rdb)

	// TUS handler
	tusH, err := tusinfra.NewTUSHandler(cfg.MinIO, tusinfra.TUSDeps{
		Files:           fileRepo,
		Lessons:         lessonRepo,
		Courses:         courseRepo,
		Users:           userRepo,
		Queue:           queue,
		Bucket:          cfg.MinIO.MinIOBucket,
		JWTAccessSecret: cfg.JWT.JWTAccessSecret,
	}, log)
	if err != nil {
		log.Fatal("tus handler", zap.Error(err))
	}

	// Services
	userSvc := service.NewUserService(userRepo, cfg.JWT)
	courseSvc := service.NewCourseService(courseRepo, lessonRepo, quizRepo, fileRepo, syllabusRepo, queue, cache, storage, ragClient)
	fileSvc := service.NewFileService(fileRepo, lessonRepo, courseRepo, figureRepo, userRepo, queue, storage, ragClient, cfg.MinIO.MinIOBucket)
	figureSvc := service.NewFigureService(figureRepo, storage)
	chatSvc := service.NewChatService(chatRepo, courseRepo, userRepo, ragClient, figureSvc)
	quizSvc := service.NewQuizService(quizRepo, courseRepo, lessonRepo, queue, cache, ragClient)
	lessonPlanSvc := service.NewLessonPlanService(
		courseRepo,
		lessonRepo,
		syllabusRepo,
		storage,
		ragClient,
		cache,
		cfg.MinIO.MinIOBucket,
	)
	syllabusSvc := service.NewSyllabusService(
		courseRepo,
		lessonRepo,
		syllabusRepo,
		storage,
		ragClient,
		lessonPlanSvc,
		cache,
		cfg.MinIO.MinIOBucket,
	)
	// Resume lesson-plan PDFs left pending/generating by a previous process.
	go lessonPlanSvc.ResumeBacklog(context.Background())
	analyticsSvc := service.NewAnalyticsService(analyticsRepo)
	progressSvc := service.NewProgressService(progressRepo, lessonRepo, courseRepo)

	// Handlers
	userH := handler.NewUserHandler(userSvc)
	courseH := handler.NewCourseHandler(courseSvc)
	lessonH := handler.NewLessonHandler(courseSvc)
	fileH := handler.NewFileHandler(fileSvc)
	quizH := handler.NewQuizHandler(quizSvc)
	syllabusH := handler.NewSyllabusHandler(syllabusSvc)
	lessonPlanH := handler.NewLessonPlanHandler(lessonPlanSvc)
	chatH := handler.NewChatHandler(chatSvc)
	analytH := handler.NewAnalyticsHandler(analyticsSvc)
	healthH := handler.NewHealthHandler()
	progressH := handler.NewProgressHandler(progressSvc)
	figureH := handler.NewFigureHandler(figureSvc, courseSvc)

	router := handler.NewRouter(userH, courseH, lessonH, fileH, quizH, syllabusH, lessonPlanH, figureH, progressH, chatH, analytH, healthH, tusH, rateLimiter, cfg, log)

	// Workers
	workerCtx, workerCancel := context.WithCancel(ctx)
	defer workerCancel()

	go func() {
		if err := worker.StartIngestDoneWorker(workerCtx, js, worker.IngestDoneWorkerDeps{
			Files:     fileRepo,
			Lessons:   lessonRepo,
			RagClient: ragClient,
		}, log); err != nil {
			log.Error("ingest_done_worker stopped", zap.Error(err))
		}
	}()

	go func() {
		if err := worker.StartQuizDoneWorker(workerCtx, js, worker.QuizDoneWorkerDeps{
			Quizzes: quizRepo,
			Lessons: lessonRepo,
			Courses: courseRepo,
			Queue:   queue,
			Cache:   cache,
		}, log); err != nil {
			log.Error("quiz_done_worker stopped", zap.Error(err))
		}
	}()

	// HTTP Server
	srv := &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		sig := <-sigCh
		log.Info("shutting down", zap.String("signal", sig.String()))

		workerCancel()
		srv.Shutdown(context.Background())
	}()

	log.Info("server starting", zap.String("addr", srv.Addr))
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal("server error", zap.Error(err))
	}
	log.Info("server stopped")
}

func runMigrations(dsn string, log *zap.Logger) {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		log.Fatal("migration source", zap.Error(err))
	}

	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+strings.TrimPrefix(dsn, "postgres://"))
	if err != nil {
		log.Fatal("migration init", zap.Error(err))
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		log.Fatal("migration run", zap.Error(err))
	}
	log.Info("migrations applied")
}
