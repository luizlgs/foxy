package music

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
)

// oggReader extrai os pacotes Opus de um stream Ogg (o que o ffmpeg gera com
// "-f ogg"). Cada pacote é um quadro de áudio pronto para o Discord.
//
// Formato de uma página Ogg (RFC 3533):
//
//	"OggS" | versão(1) | tipo(1) | granule(8) | serial(4) | seq(4) | crc(4) |
//	nº de segmentos(1) | tabela de segmentos(n) | dados
//
// Um pacote é a soma de segmentos consecutivos; termina no primeiro segmento
// com menos de 255 bytes e pode continuar na página seguinte.
type oggReader struct {
	r       *bufio.Reader
	pending [][]byte // pacotes já montados, ainda não entregues
	partial []byte   // pacote que continua na próxima página
}

func newOggReader(r io.Reader) *oggReader {
	return &oggReader{r: bufio.NewReaderSize(r, 64*1024)}
}

var oggMagic = []byte("OggS")

// NextPacket devolve o próximo pacote de áudio Opus. Os pacotes de
// cabeçalho (OpusHead e OpusTags) são pulados. Devolve io.EOF no fim.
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
		return err // io.EOF: fim normal do stream
	}
	if !bytes.Equal(header[:4], oggMagic) {
		return errors.New("stream ogg inválido: assinatura OggS não encontrada")
	}
	// As flags (header[5]) não precisam ser lidas: um pacote que continua na
	// próxima página já fica guardado em o.partial.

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
