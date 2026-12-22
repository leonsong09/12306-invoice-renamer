package processor

import (
	"path/filepath"
	"testing"

	"TrainTicketsTool/internal/invoice"
	"TrainTicketsTool/internal/testpdf"
)

func TestRunWithProgressReportsScanningAndProcessing(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "train.pdf"), testpdf.PlainXMLPDF(xbrlForProcessor))
	writeFile(t, filepath.Join(inDir, "random.pdf"), testpdf.SimpleTextPDF([]string{"普通文档", "无票据字段"}))
	writeFile(t, filepath.Join(inDir, "note.txt"), []byte("ignored"))

	var events []Progress
	logs := newLogCollector()
	sum, err := RunWithProgress(Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel}, logs.Add, func(p Progress) {
		events = append(events, p)
	})
	if err != nil {
		t.Fatalf("RunWithProgress error: %v", err)
	}
	if sum.Found != 2 || sum.Succeeded != 1 || sum.Failed != 1 || sum.Skipped != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	if len(events) < 3 {
		t.Fatalf("expected scanning + processing events, got %+v", events)
	}
	if events[0].Phase != PhaseScanning || events[0].Total != 2 || events[0].Done != 0 {
		t.Errorf("first event = %+v, want scanning total=2", events[0])
	}
	if events[1].Phase != PhaseProcessing || events[1].Done != 0 || events[1].Total != 2 {
		t.Errorf("second event = %+v, want processing 0/2", events[1])
	}
	last := events[len(events)-1]
	if last.Phase != PhaseProcessing || last.Done != 2 || last.Total != 2 {
		t.Errorf("last event = %+v, want processing 2/2", last)
	}
	prev := -1
	for _, e := range events {
		if e.Phase != PhaseProcessing {
			continue
		}
		if e.Done < prev {
			t.Errorf("progress went backwards: %+v (prev %d)", events, prev)
		}
		if e.Done < 0 || e.Done > e.Total {
			t.Errorf("progress out of range: %+v", e)
		}
		prev = e.Done
	}
}

func TestRunWithProgressNilCallbackMatchesRun(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "train.pdf"), testpdf.PlainXMLPDF(xbrlForProcessor))
	sum, err := RunWithProgress(Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel}, newLogCollector().Add, nil)
	if err != nil {
		t.Fatalf("RunWithProgress(nil) error: %v", err)
	}
	if sum.Found != 1 || sum.Succeeded != 1 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
}

func TestRunWithProgressEmptyInputDir(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	var events []Progress
	_, err := RunWithProgress(Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel}, newLogCollector().Add, func(p Progress) {
		events = append(events, p)
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, e := range events {
		if e.Total != 0 || e.Done != 0 {
			t.Errorf("empty dir progress = %+v, want zeros", e)
		}
	}
}

func TestCountCandidateFilesSkipsOutputDir(t *testing.T) {
	inDir := t.TempDir()
	sub := filepath.Join(inDir, "out")
	if err := EnsureDir(sub); err != nil {
		t.Fatalf("EnsureDir: %v", err)
	}
	writeFile(t, filepath.Join(inDir, "a.pdf"), []byte("x"))
	writeFile(t, filepath.Join(inDir, "b.xml"), []byte("x"))
	writeFile(t, filepath.Join(inDir, "c.txt"), []byte("x"))
	writeFile(t, filepath.Join(sub, "ignored.pdf"), []byte("x"))
	if got := countCandidateFiles(inDir, sub); got != 2 {
		t.Errorf("countCandidateFiles = %d, want 2 (pdf+xml, skipping output dir)", got)
	}
	if got := countCandidateFiles(inDir, ""); got != 3 {
		t.Errorf("countCandidateFiles without skip = %d, want 3", got)
	}
}
