package web

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"ncm/internal/database"
)

var soundsPage = template.Must(template.ParseFS(assets, "assets/sounds.html"))

type soundRequest struct {
	Name     string `json:"name"`
	Filename string `json:"filename"`
	Data     []byte `json:"audio_base64"`
}

func decodeSound(w http.ResponseWriter, r *http.Request) (soundRequest, bool) {
	var req soundRequest
	// JSON base64 needs roughly 4/3 of the maximum raw file size.
	r.Body = http.MaxBytesReader(w, r.Body, 3*1024*1024)
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		deny(w, 400, "Invalid sound request or file too large (maximum 2 MiB audio)")
		return req, false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		deny(w, 400, "Invalid JSON request")
		return req, false
	}
	req.Name = strings.TrimSpace(req.Name)
	return req, true
}

// Recognize bounded common PCM WAV and MPEG Layer III audio. Never execute a
// decoder on the server; the browser performs actual decoding during playback.
func soundMIME(name string, b []byte) (string, error) {
	invalid := fmt.Errorf("%w: upload a valid PCM WAV or MP3 (maximum 2 MiB)", database.ErrInvalid)
	if len(b) < 12 || len(b) > database.MaxSoundBytes {
		return "", invalid
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".wav":
		if string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" || uint64(binary.LittleEndian.Uint32(b[4:8]))+8 != uint64(len(b)) {
			return "", invalid
		}
		formatOK, dataOK := false, false
		var blockSize uint16
		var dataLen int
		for i := 12; i+8 <= len(b); {
			n := int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
			start := i + 8
			if n < 0 || n > len(b)-start {
				return "", invalid
			}
			chunk := b[start : start+n]
			switch string(b[i : i+4]) {
			case "fmt ":
				if n < 16 || binary.LittleEndian.Uint16(chunk[:2]) != 1 {
					return "", invalid
				}
				channels := binary.LittleEndian.Uint16(chunk[2:4])
				rate := binary.LittleEndian.Uint32(chunk[4:8])
				bits := binary.LittleEndian.Uint16(chunk[14:16])
				blockSize = binary.LittleEndian.Uint16(chunk[12:14])
				formatOK = (channels == 1 || channels == 2) && rate >= 8000 && rate <= 48000 && (bits == 8 || bits == 16 || bits == 24 || bits == 32) && blockSize == channels*(bits/8) && binary.LittleEndian.Uint32(chunk[8:12]) == rate*uint32(blockSize)
			case "data":
				dataOK = n > 0
				dataLen = n
			}
			i = start + n + n%2
		}
		if formatOK && dataOK && blockSize > 0 && dataLen%int(blockSize) == 0 {
			return "audio/wav", nil
		}
	case ".mp3":
		pos := 0
		if len(b) >= 10 && string(b[:3]) == "ID3" {
			size := 0
			for _, v := range b[6:10] {
				if v&128 != 0 {
					return "", invalid
				}
				size = (size << 7) | int(v)
			}
			pos = 10 + size
			if b[5]&0x10 != 0 && b[3] == 4 {
				pos += 10
			}
		}
		if pos < 0 || pos > len(b)-4 {
			return "", invalid
		}
		n := mp3FrameLength(b[pos:])
		if n > 0 && n <= len(b)-pos-4 {
			next := mp3FrameLength(b[pos+n:])
			if next > 0 && next <= len(b)-pos-n {
				return "audio/mpeg", nil
			}
		}
	}
	return "", invalid
}
func mp3FrameLength(b []byte) int {
	if len(b) < 4 {
		return 0
	}
	h := binary.BigEndian.Uint32(b[:4])
	if h&0xffe00000 != 0xffe00000 {
		return 0
	}
	version := (h >> 19) & 3
	layer := (h >> 17) & 3
	rateIndex := (h >> 10) & 3
	bitIndex := (h >> 12) & 15
	if version == 1 || layer != 1 || rateIndex == 3 || bitIndex == 0 || bitIndex == 15 {
		return 0
	}
	rates := []int{44100, 48000, 32000}
	rate := rates[rateIndex]
	bitrates := []int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
	factor := 144
	if version != 3 {
		bitrates = []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
		factor = 72
		rate /= 2
		if version == 0 {
			rate /= 2
		}
	}
	return factor*bitrates[bitIndex]*1000/rate + int((h>>9)&1)
}

func (a *Auth) registerSounds(mux *http.ServeMux, app string) {
	mux.HandleFunc("GET /manage/sounds", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = soundsPage.ExecuteTemplate(w, "sounds.html", pageFor(r, app))
	})
	mux.HandleFunc("GET /api/sounds", func(w http.ResponseWriter, r *http.Request) {
		list, err := a.store.ListSounds(r.Context())
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, list)
	})
	mux.HandleFunc("GET /api/sounds/{id}/audio", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		f, err := a.store.SoundAudio(r.Context(), id)
		if err != nil {
			manageError(w, err)
			return
		}
		if f.Data == nil {
			f.Data, err = assets.ReadFile("assets/default.wav")
			if err != nil {
				manageError(w, err)
				return
			}
			f.MIME = "audio/wav"
		}
		w.Header().Set("Content-Type", f.MIME)
		w.Header().Set("Cache-Control", "no-store")
		// Permit browser range requests and streaming; do not use the uploaded filename as a path.
		http.ServeContent(w, r, "sound", time.Time{}, bytes.NewReader(f.Data))
	})
	mux.HandleFunc("GET /api/alerts/sound", func(w http.ResponseWriter, r *http.Request) {
		rows, err := a.store.ActiveSoundAlerts(r.Context())
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, rows)
	})
	mux.HandleFunc("POST /api/admin/sounds", func(w http.ResponseWriter, r *http.Request) {
		req, ok := decodeSound(w, r)
		if !ok {
			return
		}
		mime, err := soundMIME(req.Filename, req.Data)
		if err != nil {
			manageError(w, err)
			return
		}
		id, err := a.store.CreateSound(r.Context(), req.Name, req.Filename, mime, req.Data)
		if err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 201, map[string]int64{"id": id})
	})
	mux.HandleFunc("PUT /api/admin/sounds/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		req, ok := decodeSound(w, r)
		if !ok {
			return
		}
		mime := ""
		if req.Data != nil {
			var err error
			mime, err = soundMIME(req.Filename, req.Data)
			if err != nil {
				manageError(w, err)
				return
			}
		} else if req.Filename != "" {
			deny(w, 400, "Filename requires audio data")
			return
		}
		if err := a.store.UpdateSound(r.Context(), id, req.Name, req.Filename, mime, req.Data); err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("DELETE /api/admin/sounds/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := a.store.DeleteSound(r.Context(), id); err != nil {
			manageError(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
