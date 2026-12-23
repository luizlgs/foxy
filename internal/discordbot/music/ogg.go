package music

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
)

type oggReader struct {
	r       *bufio.Reader
	pending [][]byte
	partial []byte
}

func newOggReader(r io.Reader) *oggReader {
	return &oggReader{r: bufio.NewReaderSize(r, 64*1024)}
}

var oggMagic = []byte("OggS")

func (o *oggReader) NextPacket() ([]byte, error) {
	for {
		for len(o.pending) > 0 {
			p := o.pending[0]
			o.pending = o.pending[1:]
			if isOpusHeader(p) {
				continue
			}
			return p, nil
		}
		if err := o.readPage(); err != nil {
			return nil, err
		}
	}
}

func isOpusHeader(p []byte) bool {
	return bytes.HasPrefix(p, []byte("OpusHead")) || bytes.HasPrefix(p, []byte("OpusTags"))
}

func (o *oggReader) readPage() error {
	var header [27]byte
	if _, err := io.ReadFull(o.r, header[:]); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return fmt.Errorf("página ogg incompleta: %w", err)
		}
		return err
	}
	if !bytes.Equal(header[:4], oggMagic) {
		return errors.New("stream ogg inválido: assinatura OggS não encontrada")
	}

	segments := make([]byte, header[26])
	if _, err := io.ReadFull(o.r, segments); err != nil {
		return fmt.Errorf("lendo tabela de segmentos: %w", err)
	}

	total := 0
	for _, s := range segments {
		total += int(s)
	}
	data := make([]byte, total)
	if _, err := io.ReadFull(o.r, data); err != nil {
		return fmt.Errorf("lendo dados da página: %w", err)
	}

	offset := 0
	for _, s := range segments {
		o.partial = append(o.partial, data[offset:offset+int(s)]...)
		offset += int(s)
		if s < 255 {
			o.pending = append(o.pending, o.partial)
			o.partial = nil
		}
	}
	return nil
}
