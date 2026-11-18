-- Figures extracted from source PDFs/PPTs. Captions are written by RAGPy
-- (directly, during the captioning pass) and read by the backend.
CREATE TABLE IF NOT EXISTS figures (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    lesson_id UUID REFERENCES lessons(id) ON DELETE SET NULL,
    file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    page_no INT,
    bbox JSONB,
    object_key TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    width INT,
    height INT,
    caption TEXT,
    caption_model TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_figures_course ON figures(course_id);
CREATE INDEX IF NOT EXISTS idx_figures_file ON figures(file_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_figures_course_sha ON figures(course_id, sha256);
