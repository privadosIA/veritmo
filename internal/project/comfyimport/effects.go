package comfyimport

import "strings"

// effects.go says, for the nodes Veritmo does not translate but recognises, what the result will lack: the report names the part and its effect, never only
// "not translated" (change import-every-generator, design D5).

// effectOf is what is lost when the node is not translated, and false when the class is not one of the recognised ones.
func effectOf(class string) (string, bool) {
	if e, ok := classEffects[class]; ok {
		return e, true
	}
	if videoLoaders[class] != "" || imageSetLoaders[class] != "" {
		return "", false
	}
	for _, p := range onlinePrefixes {
		if strings.HasPrefix(class, p) {
			return "this node calls an online service and Veritmo does not call it: that part of the result will be missing", true
		}
	}
	if strings.HasPrefix(class, "IPAdapter") {
		return "the style or subject of its reference picture will not guide the result (use the picture as the scene's reference with an engine that takes one)", true
	}
	for _, s := range preprocessorSuffixes {
		if strings.HasSuffix(class, s) {
			return "its control map is not used: Veritmo's renderers take no ControlNet, so the result will not follow that guide picture", true
		}
	}
	return "", false
}

// onlinePrefixes are the nodes that call a paid online model (ComfyUI's API nodes).
var onlinePrefixes = []string{
	"Gemini", "OpenAI", "ByteDance", "Tripo", "Kling", "Runway", "Vidu", "Luma", "Pika", "Pixverse", "Moonvalley", "Recraft", "Stability", "Ideogram",
	"Veo", "Sora", "Wan2.5", "Hailuo", "MiniMax", "Rodin", "Bria", "Seedream", "Seedance", "Grok", "Magnific", "Topaz", "Meshy", "Hunyuan3D",
}

// preprocessorSuffixes end the classes of the ControlNet preprocessors (comfyui_controlnet_aux and the core Canny).
var preprocessorSuffixes = []string{"Preprocessor", "Preprocessor_Provider", "Detector"}

var classEffects = map[string]string{
	"Canny":                                 "its edge map is not used: Veritmo's renderers take no ControlNet, so the result will not follow that guide picture",
	"ControlNetApplyAdvanced":               "the result will not follow the ControlNet guide picture",
	"ControlNetApply":                       "the result will not follow the ControlNet guide picture",
	"ControlNetLoader":                      "the ControlNet model is not used",
	"ReferenceLatent":                       "the reference picture will not condition the result (only an engine with references, as FLUX Kontext, takes it as the retouch picture)",
	"ImageStitch":                           "the pictures it joins are not combined",
	"ComfySwitchNode":                       "which branch of the workflow runs is not decided: the first one is read",
	"GetImageSize":                          "the size taken from a picture is not read: the scene keeps the size written elsewhere",
	"LTXVLatentUpsampler":                   "the latent upscale pass is not applied: the clip keeps its first resolution",
	"LatentUpscaleModelLoader":              "the latent upscale model is not used",
	"CFGNorm":                               "the CFG normalisation is not applied",
	"TextGenerateV2":                        "the prompt written by a language model inside the workflow is not generated: the text the workflow had in it is read",
	"LoadVideo":                             "the video is asked for as an input; what is done with it is read only when it feeds a node Veritmo translates",
	"LoadAudio":                             "the audio file is asked for; Veritmo uses it only as the clip's soundtrack",
	"RecordAudio":                           "the microphone recording is not part of the scene",
	"JoinImageWithAlpha":                    "the transparency mask is not applied",
	"ImageToMask":                           "the mask is not used",
	"InvertMask":                            "the mask is not used",
	"SetLatentNoiseMask":                    "the inpainting mask is not used: the whole picture is redrawn",
	"VAEEncodeForInpaint":                   "the inpainting mask is not used: the whole picture is redrawn",
	"InpaintModelConditioning":              "the inpainting mask is not used: the whole picture is redrawn",
	"HypernetworkLoader":                    "the hypernetwork is not applied",
	"TrimVideoLatent":                       "the start of the video is not trimmed",
	"VHS_LoadAudio":                         "the audio file is asked for; Veritmo uses it only as the clip's soundtrack",
	"BatchImagesNode":                       "the pictures are not batched: the first one is read",
	"ImageBatchMulti":                       "the pictures are not batched: the first one is read",
	"ImageFromBatch":                        "a picture is taken from a batch: the whole batch is read as the first picture",
	"FluxKontextMultiReferenceLatentMethod": "how the references are combined is not applied",
}
