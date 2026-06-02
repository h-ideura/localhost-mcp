package transport

import (
	"bufio"
	"bytes"
	"io"
)

type LineReader struct {
	r *bufio.Reader
}

func NewLineReader(in io.Reader) *LineReader {
	return &LineReader{r: bufio.NewReader(in)}
}

func (lr *LineReader) ReadLine() ([]byte, error) {
	line, err := lr.r.ReadBytes('\n')
	if err != nil {
		if err == io.EOF && len(line) > 0 {
			return bytes.TrimRight(line, "\r\n"), nil
		}
		return nil, err
	}
	return bytes.TrimRight(line, "\r\n"), nil
}

type LineWriter struct {
	w *bufio.Writer
}

func NewLineWriter(out io.Writer) *LineWriter {
	return &LineWriter{w: bufio.NewWriter(out)}
}

func (lw *LineWriter) WriteLine(b []byte) error {
	if _, err := lw.w.Write(b); err != nil {
		return err
	}
	if _, err := lw.w.Write([]byte("\n")); err != nil {
		return err
	}
	return lw.w.Flush()
}

