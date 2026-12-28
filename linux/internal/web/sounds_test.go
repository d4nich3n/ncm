package web

import "testing"

func TestRecognizeSoundFiles(t *testing.T) {
	wav, err := assets.ReadFile("assets/default.wav")
	if err != nil {
		t.Fatal(err)
	}
	if mime, err := soundMIME("alert.wav", wav); err != nil || mime != "audio/wav" {
		t.Fatalf("wav validation %s %v", mime, err)
	}
	if _, err = soundMIME("alert.mp3", wav); err == nil {
		t.Fatal("extension mismatch accepted")
	}
	if _, err = soundMIME("bad.wav", wav[:len(wav)-3]); err == nil {
		t.Fatal("truncated wav accepted")
	}
	// Two MPEG-1 Layer III frame headers (128 kbps / 44.1 kHz).
	// Frame recognition, not an actual audio decode test.
	header := []byte{0xff, 0xfb, 0x90, 0x64}
	n := mp3FrameLength(header)
	if n != 417 {
		t.Fatalf("frame length %d", n)
	}
	frame := make([]byte, n*2)
	copy(frame, header)
	copy(frame[n:], header)
	if mime, err := soundMIME("alert.mp3", frame); err != nil || mime != "audio/mpeg" {
		t.Fatalf("mp3 header validation %s %v", mime, err)
	}
	if _, err = soundMIME("bad.mp3", frame[:n]); err == nil {
		t.Fatal("incomplete MP3 accepted")
	}
}
