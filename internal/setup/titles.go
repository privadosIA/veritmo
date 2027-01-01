package setup

import (
	"strings"

	"veritmo/internal/capability"
)

// engineTitles are the names of the programs of the install that the person knows, by the id they have in the manifest.
var engineTitles = map[string]capability.Text{
	"sd":               {ES: "Programa de imágenes", EN: "Image program"},
	"sd-ideogram":      {ES: "Programa de imágenes con texto", EN: "Image program with text"},
	"acestep":          {ES: "Programa de música (ACE-Step)", EN: "Music program (ACE-Step)"},
	"audiocpp":         {ES: "Programa de voces y audio", EN: "Voice and audio program"},
	"whisper":          {ES: "Programa de letras (Whisper)", EN: "Lyrics program (Whisper)"},
	"whisper-cli":      {ES: "Programa de letras (Whisper)", EN: "Lyrics program (Whisper)"},
	"demucs":           {ES: "Separador de voz y música", EN: "Voice and music splitter"},
	"heartmula":        {ES: "Programa de canciones (HeartMuLa)", EN: "Song program (HeartMuLa)"},
	"piper":            {ES: "Programa de voz (Piper)", EN: "Voice program (Piper)"},
	"ncnn":             {ES: "Programa de mejora de imagen", EN: "Image upscaler"},
	"blender":          {ES: "Blender (3D)", EN: "Blender (3D)"},
	"chrome":           {ES: "Navegador para las capturas", EN: "Browser for screenshots"},
	"gsap":             {ES: "Animaciones con línea de tiempo (GSAP)", EN: "Timeline animations (GSAP)"},
	"hyperframes-libs": {ES: "Bibliotecas de los bloques de gráficos (three, d3, lottie…)", EN: "Libraries of the graphics blocks (three, d3, lottie…)"},
	"kimodo":           {ES: "Programa de movimiento", EN: "Motion program"},
	"dotnet-onnx":      {ES: "Motor .NET (ONNX)", EN: ".NET engine (ONNX)"},
	"dotnet-torch":     {ES: "Motor .NET (libtorch)", EN: ".NET engine (libtorch)"},
	"libtorch":         {ES: "Biblioteca libtorch", EN: "libtorch library"},

	// the rest of the manifest (internal/components/components.json) and the services that scripts/get-services.sh builds: a test walks both
	"diffrhythm2":    {ES: "Programa de canciones (DiffRhythm2)", EN: "Song program (DiffRhythm2)"},
	"lionclap":       {ES: "Programa que entiende la música (LAION-CLAP)", EN: "Music understanding program (LAION-CLAP)"},
	"videovision":    {ES: "Revisión de fotos y vídeo (control de edad)", EN: "Photo and video review (age check)"},
	"musetalk":       {ES: "Programa de labios (MuseTalk)", EN: "Lip-sync program (MuseTalk)"},
	"triposr":        {ES: "Programa de modelos 3D (TripoSR)", EN: "3D model program (TripoSR)"},
	"stable-fast-3d": {ES: "Programa de modelos 3D (Stable Fast 3D)", EN: "3D model program (Stable Fast 3D)"},
	"chatbox":        {ES: "Voces de Chatbox (Chatterbox y Qwen3-TTS)", EN: "Chatbox voices (Chatterbox and Qwen3-TTS)"},
	"realesrgan":     {ES: "Programa de mejora de imagen (Real-ESRGAN)", EN: "Image upscaler (Real-ESRGAN)"},
	"rife":           {ES: "Programa para suavizar el vídeo (RIFE)", EN: "Video smoothing program (RIFE)"},
	"yt-dlp":         {ES: "Descargador de vídeos (yt-dlp)", EN: "Video downloader (yt-dlp)"},
	"ffmpeg":         {ES: "Programa de vídeo y audio (FFmpeg)", EN: "Video and audio program (FFmpeg)"},
	"ffprobe":        {ES: "Lector de datos de vídeo y audio (ffprobe)", EN: "Video and audio inspector (ffprobe)"},
}

// ItemTitle is what an item is called for the person: a model by its name in the catalog, a program by what it does, never by its key (`model/sd-1-5/`,
// `archive/sd/cuda`). The variant (the backend) goes after it.
func ItemTitle(it Item, catalog []Model) capability.Text {
	var t capability.Text
	switch {
	case it.Kind == "model":
		name := it.ID
		for _, m := range catalog {
			if m.ID == it.ID && m.Name != "" {
				name = m.Name
			}
		}
		t = capability.Text{ES: name, EN: name}
	default:
		if e, ok := engineTitles[it.ID]; ok {
			t = e
		} else if it.Kind == "nuget" {
			t = capability.Text{ES: "Bibliotecas de libtorch", EN: "libtorch libraries"}
		} else {
			t = capability.Text{ES: "Programa auxiliar «" + it.ID + "»", EN: "Helper program “" + it.ID + "”"}
		}
	}
	if v := strings.TrimSpace(it.Variant); v != "" {
		t.ES += " · " + v
		t.EN += " · " + v
	}
	return t
}

// ItemTitleOfKey is the same for an item known by its key ("kind/id/variant"), as the record of an install keeps it.
func ItemTitleOfKey(key string, catalog []Model) capability.Text {
	parts := strings.SplitN(key, "/", 3)
	it := Item{Kind: parts[0]}
	if len(parts) > 1 {
		it.ID = parts[1]
	}
	if len(parts) > 2 {
		it.Variant = parts[2]
	}
	return ItemTitle(it, catalog)
}
