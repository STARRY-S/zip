//go:build zip64

package zip

import (
	"crypto/sha256"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"testing"
	"time"
)

func write1GB(chunk []byte, w ...io.Writer) error {
	mw := io.MultiWriter(w...)
	for range 1 << 10 {
		if _, err := mw.Write(chunk); err != nil {
			return err
		}
	}

	return nil
}

func TestUpdaterOverwriteZip64(t *testing.T) {
	tempDir := os.Getenv("TEMP_DIR")
	if tempDir == "" {
		tempDir = os.TempDir()
	}

	type fileinfo struct {
		name     string
		modified time.Time
		chunk    []byte
		digest   string
	}
	// Prepare 5 files
	files := make([]fileinfo, 5)
	for i := range files {
		files[i].name = fmt.Sprintf("%v.txt", i)
		files[i].modified = time.Date(2025, 1, 1, 1, 1, 1, 0, time.UTC)
		chunk := make([]byte, 1<<20) // 1MB
		for j := range chunk {
			chunk[j] = byte(rand.Int32())
		}
		files[i].chunk = chunk
	}

	validateFiles := func(zipFiles []*File) error {
		if len(zipFiles) != len(files) {
			return fmt.Errorf("files size mismatch")
		}
		buf := make([]byte, bufferSize)
		for i, file := range zipFiles {
			if file.Name != files[i].name {
				return fmt.Errorf("updated file name mismatch")
			}
			if !file.Modified.Equal(files[i].modified) {
				return fmt.Errorf("file modified mismatch")
			}

			rc, err := file.Open()
			if err != nil {
				return err
			}
			h := sha256.New()
			if _, err := io.CopyBuffer(h, rc, buf); err != nil {
				return err
			}
			rc.Close()

			s := fmt.Sprintf("%x", h.Sum(nil))
			if files[i].digest != s {
				return fmt.Errorf("digest mismatch %q: expected %q != actual %q",
					file.Name, files[i].digest, s)
			}
			t.Logf("file %q sha256sum %q pass", file.Name, s)
		}
		return nil
	}

	// Prepare zip64 archive
	f, err := os.CreateTemp(tempDir, "test-append-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	t.Logf("create zip file %v", f.Name())

	// Write 5 * 1GB files
	w := NewWriter(f)
	for i := range files {
		fw, err := w.CreateHeader(&FileHeader{
			Name:     files[i].name,
			Method:   Store,
			Modified: files[i].modified,
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("writing %v to zip", files[i].name)
		h := sha256.New()
		if err := write1GB(files[i].chunk, fw, h); err != nil {
			t.Fatal(err)
		}
		files[i].digest = fmt.Sprintf("%x", h.Sum(nil))
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	originalSize, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}

	// Update(append) zip file with same size file (1GB)
	u, err := NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}
	for i := range files {
		t.Logf("appending %v to zip", files[i].name)

		start := time.Now()
		fw, err := u.AppendHeader(&FileHeader{
			Name:     files[i].name,
			Method:   Store,
			Modified: files[i].modified,
		}, APPEND_MODE_OVERWRITE)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("rewind data of file %q spent: %v", files[i].name, time.Since(start))

		start = time.Now()
		if err := write1GB(files[i].chunk, fw); err != nil {
			t.Fatal(err)
		}

		t.Logf("write data of file %q spent: %v", files[i].name, time.Since(start))
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}

	// The replaced files in zip archive should same with the original one
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}
	if size != originalSize {
		t.Fatal("replaced file size should identical with original file")
	}

	r, err := NewReader(f, size)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.File) != len(files) {
		t.Fatalf("updated file should have %d headers", len(files))
	}
	if err := validateFiles(r.File); err != nil {
		t.Fatal(err)
	}

	// Update(append) zip file with small file (1KB)
	u, err = NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}

	smallFileContent := "Hello World!\n"
	filename := files[0].name
	t.Logf("replace %v with small file to zip", filename)

	start := time.Now()
	writer, err := u.AppendHeader(&FileHeader{
		Name:     filename,
		Method:   Store,
		Modified: time.Date(2025, 2, 2, 2, 2, 3, 0, time.UTC),
	}, APPEND_MODE_OVERWRITE)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("rewind data of file %q spent: %v", filename, time.Since(start))
	start = time.Now()
	if _, err := writer.Write([]byte(smallFileContent)); err != nil {
		t.Error(err)
	}
	t.Logf("write data of file %q spent: %v", filename, time.Since(start))

	if err := u.Close(); err != nil {
		t.Fatal(err)
	}

	size, err = f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}
	r, err = NewReader(f, size)
	if err != nil {
		t.Fatal(err)
	}

	files = files[1:]
	h := sha256.New()
	h.Write([]byte(smallFileContent))
	files = append(files, fileinfo{
		name:     filename,
		chunk:    nil,
		digest:   fmt.Sprintf("%x", h.Sum(nil)),
		modified: time.Date(2025, 2, 2, 2, 2, 3, 0, time.UTC),
	})

	if err := validateFiles(r.File); err != nil {
		t.Fatal(err)
	}
}
