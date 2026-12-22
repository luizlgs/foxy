package music

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// oggPage monta uma página Ogg com os segmentos dados (sem CRC válido: o
// leitor não confere CRC).
func oggPage(segments []byte, data []byte) []byte {
	var b bytes.Buffer
	b.WriteString("OggS")
	b.WriteByte(0)                 // versão
	b.WriteByte(0)                 // flags
	b.Write(make([]byte, 8+4+4+4)) // granule, serial, seq, crc
	b.WriteByte(byte(len(segments)))
	b.Write(segments)
	b.Write(data)
	return b.Bytes()
}

// lacing devolve a tabela de segmentos de um pacote de tamanho n.
func lacing(n int) []byte {
	var segs []byte
	for n >= 255 {
		segs = append(segs, 255)
		n -= 255
	}
	return append(segs, byte(n))
}

func readAll(t *testing.T, r *oggReader) [][]byte {
	t.Helper()
	var out [][]byte
	for {
		p, err := r.NextPacket()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
}

func TestOggReader(t *testing.T) {
	head := []byte("OpusHead\x01\x02")
	tags := []byte("OpusTags....")
	small := bytes.Repeat([]byte{1}, 100)
	big := bytes.Repeat([]byte{2}, 600) // 600 = 255 + 255 + 90: três segmentos

	var stream bytes.Buffer
	stream.Write(oggPage(lacing(len(head)), head))
	stream.Write(oggPage(lacing(len(tags)), tags))
	// Dois pacotes na mesma página.
	stream.Write(oggPage(append(lacing(len(small)), lacing(len(big))...), append(append([]byte{}, small...), big...)))

	got := readAll(t, newOggReader(&stream))
	if len(got) != 2 {
		t.Fatalf("pacotes = %d, esperava 2 (cabeçalhos pulados)", len(got))
	}
	if !bytes.Equal(got[0], small) || !bytes.Equal(got[1], big) {
		t.Errorf("conteúdo dos pacotes errado: tamanhos %d e %d", len(got[0]), len(got[1]))
	}
}

func TestOggReaderPacoteEntrePaginas(t *testing.T) {
	// Um pacote de 300 bytes: 255 na primeira página (termina em segmento
	// cheio, então continua), 45 na segunda.
	pkt := bytes.Repeat([]byte{7}, 300)
	var stream bytes.Buffer
	stream.Write(oggPage([]byte{255}, pkt[:255]))
	stream.Write(oggPage([]byte{45}, pkt[255:]))

	got := readAll(t, newOggReader(&stream))
	if len(got) != 1 || !bytes.Equal(got[0], pkt) {
		t.Fatalf("esperava 1 pacote de 300 bytes, veio %d pacotes", len(got))
	}
}

func TestOggReaderInvalido(t *testing.T) {
	r := newOggReader(bytes.NewReader(bytes.Repeat([]byte("x"), 40)))
	if _, err := r.NextPacket(); err == nil || errors.Is(err, io.EOF) {
		t.Errorf("esperava erro de assinatura, veio %v", err)
	}

	truncada := oggPage([]byte{10}, []byte("abc")) // diz 10 bytes, tem 3
	r = newOggReader(bytes.NewReader(truncada))
	if _, err := r.NextPacket(); err == nil || errors.Is(err, io.EOF) {
		t.Errorf("esperava erro de página incompleta, veio %v", err)
	}
}
