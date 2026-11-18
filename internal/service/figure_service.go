package service

import (
	"context"
	"time"

	"github.com/Amanyd/backend/internal/domain"
	"github.com/Amanyd/backend/internal/port"
	"github.com/google/uuid"
)

type FigureService struct {
	figures port.FigureRepository
	storage port.ObjectStorage
}

func NewFigureService(figures port.FigureRepository, storage port.ObjectStorage) *FigureService {
	return &FigureService{figures: figures, storage: storage}
}

func (s *FigureService) enrich(ctx context.Context, figure *domain.Figure) {
	if figure.ObjectKey == "" {
		return
	}
	url, err := s.storage.PresignView(ctx, figure.ObjectKey, "figure", 6*time.Hour)
	if err == nil {
		figure.URL = url
	}
}

func (s *FigureService) ListByCourse(ctx context.Context, courseID uuid.UUID) ([]domain.Figure, error) {
	figures, err := s.figures.ListByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	for index := range figures {
		s.enrich(ctx, &figures[index])
	}
	return figures, nil
}

func (s *FigureService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Figure, error) {
	figure, err := s.figures.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	s.enrich(ctx, figure)
	return figure, nil
}
