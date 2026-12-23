package kit

import (
	"encoding/binary"
	"errors"
	"math"
)

// EncodeWAV writes mono samples as a 16-bit PCM WAV at Rate.
func EncodeWAV(x []float32) []byte {
	data := make([]byte, 44+len(x)*2)
	copy(data[0:], "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(36+len(x)*2))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1) // PCM
	binary.LittleEndian.PutUint16(data[22:], 1) // mono
	binary.LittleEndian.PutUint32(data[24:], Rate)
	binary.LittleEndian.PutUint32(data[28:], Rate*2)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(len(x)*2))
	for i, v := range x {
		s := math.Max(-1, math.Min(1, float64(v)))
		binary.LittleEndian.PutUint16(data[44+i*2:], uint16(int16(math.Round(s*32767))))
	}
	return data
}

// DecodeWAV reads what EncodeWAV writes (mono 16-bit PCM at Rate).
func DecodeWAV(data []byte) ([]float32, error) {
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" || string(data[36:40]) != "data" {
		return nil, errors.New("not a WAV of a kit")
	}
	if binary.LittleEndian.Uint16(data[22:]) != 1 || binary.LittleEndian.Uint32(data[24:]) != Rate || binary.LittleEndian.Uint16(data[34:]) != 16 {
		return nil, errors.New("a WAV of a kit is mono, 16-bit, 44100 Hz")
	}
	n := int(binary.LittleEndian.Uint32(data[40:])) / 2
	if n > (len(data)-44)/2 {
		n = (len(data) - 44) / 2
	}
	out := make([]float32, n)
	for i := range out {
		out[i] = float32(int16(binary.LittleEndian.Uint16(data[44+i*2:]))) / 32767
	}
	return out, nil
}
