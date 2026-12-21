package comfyimport

// The widget tables. ComfyUI's editor format (what the Save button writes) keeps the values of a node's widgets as a list, by position. This table is the
// interface of each node class Veritmo translates (and of the plumbing it walks through): the names of its widget values, in the order the editor stores
// them. It is written for Veritmo from the nodes' documented fields and checked against the workflows in testdata; no code of ComfyUI is copied.
//
// A name "-" is a value the editor stores that is not an input (the "control after generate" of a seed): it takes its
// place and is dropped. A class lists its optional trailing widgets with `optional`: newer ComfyUI versions append widgets, so a file with fewer values
// than the table is read as far as it goes, while one with more values than the table names is never read (a widget could have been inserted).

// widgetSpec is the widget values of one node class.
type widgetSpec struct {
	names []string
	// optional is how many of the last names may be missing from an older file.
	optional int
}

func w(names ...string) widgetSpec { return widgetSpec{names: names} }

func wOpt(optional int, names ...string) widgetSpec {
	return widgetSpec{names: names, optional: optional}
}

var widgetTables = map[string]widgetSpec{
	// Loaders.
	"CheckpointLoaderSimple":    w("ckpt_name"),
	"CheckpointLoader":          w("config_name", "ckpt_name"),
	"ImageOnlyCheckpointLoader": w("ckpt_name"),
	"UNETLoader":                wOpt(1, "unet_name", "weight_dtype"),
	"DiffusionModelLoader":      wOpt(1, "unet_name", "weight_dtype"),
	"UnetLoaderGGUF":            w("unet_name"),
	"UnetLoaderGGUFAdvanced":    wOpt(3, "unet_name", "dequant_dtype", "patch_dtype", "patch_on_device"),
	"CLIPLoader":                wOpt(2, "clip_name", "type", "device"),
	"DualCLIPLoader":            wOpt(2, "clip_name1", "clip_name2", "type", "device"),
	"TripleCLIPLoader":          w("clip_name1", "clip_name2", "clip_name3"),
	"QuadrupleCLIPLoader":       w("clip_name1", "clip_name2", "clip_name3", "clip_name4"),
	"CLIPLoaderGGUF":            wOpt(1, "clip_name", "type"),
	"DualCLIPLoaderGGUF":        wOpt(1, "clip_name1", "clip_name2", "type"),
	"TripleCLIPLoaderGGUF":      w("clip_name1", "clip_name2", "clip_name3"),
	"QuadrupleCLIPLoaderGGUF":   w("clip_name1", "clip_name2", "clip_name3", "clip_name4"),
	"VAELoader":                 w("vae_name"),
	"LoraLoader":                w("lora_name", "strength_model", "strength_clip"),
	"LoraLoaderModelOnly":       w("lora_name", "strength_model"),
	"UpscaleModelLoader":        w("model_name"),
	"CLIPVisionLoader":          w("clip_name"),

	// Text.
	"CLIPTextEncode":     w("text"),
	"CLIPTextEncodeFlux": w("clip_l", "t5xxl", "guidance"),
	"CLIPTextEncodeSDXL": w("width", "height", "crop_w", "crop_h", "target_width", "target_height", "text_g", "text_l"),
	"CLIPSetLastLayer":   w("stop_at_clip_layer"),
	"FluxGuidance":       w("guidance"),
	"CLIPVisionEncode":   w("crop"),

	// Samplers and what they read.
	"KSampler": w("seed", "-", "steps", "cfg", "sampler_name", "scheduler", "denoise"),
	"KSamplerAdvanced": w("add_noise", "noise_seed", "-", "steps", "cfg", "sampler_name", "scheduler", "start_at_step", "end_at_step",
		"return_with_leftover_noise"),
	"SamplerCustom":         w("add_noise", "noise_seed", "-", "cfg"),
	"SamplerCustomAdvanced": w(),
	"KSamplerSelect":        w("sampler_name"),
	"RandomNoise":           w("noise_seed", "-"),
	"DisableNoise":          w(),
	"CFGGuider":             w("cfg"),
	"BasicGuider":           w(),
	"DualCFGGuider":         w("cfg_conds", "cfg_cond2_negative", "style"),

	// Sigmas.
	"BasicScheduler":           w("scheduler", "steps", "denoise"),
	"KarrasScheduler":          w("steps", "sigma_max", "sigma_min", "rho"),
	"ExponentialScheduler":     w("steps", "sigma_max", "sigma_min"),
	"PolyexponentialScheduler": w("steps", "sigma_max", "sigma_min", "rho"),
	"VPScheduler":              w("steps", "beta_d", "beta_min", "eps_s"),
	"SDTurboScheduler":         w("steps", "denoise"),
	"LTXVScheduler":            w("steps", "max_shift", "base_shift", "stretch", "terminal"),
	"AlignYourStepsScheduler":  w("model_type", "steps", "denoise"),
	"BetaSamplingScheduler":    w("steps", "alpha", "beta"),
	"LaplaceScheduler":         w("steps", "sigma_max", "sigma_min", "mu", "beta"),
	"GITSScheduler":            w("coeff", "steps", "denoise"),
	"ManualSigmas":             w("sigmas"),
	"Flux2Scheduler":           w("steps", "width", "height"),
	"SplitSigmas":              w("step"),
	"FlipSigmas":               w(),
	"SplitSigmasDenoise":       w("denoise"),

	// Latents and video starts.
	"EmptyLatentImage":         w("width", "height", "batch_size"),
	"EmptySD3LatentImage":      w("width", "height", "batch_size"),
	"EmptyFlux2LatentImage":    w("width", "height", "batch_size"),
	"EmptyHunyuanLatentVideo":  w("width", "height", "length", "batch_size"),
	"EmptyLTXVLatentVideo":     w("width", "height", "length", "batch_size"),
	"EmptyMochiLatentVideo":    w("width", "height", "length", "batch_size"),
	"EmptyCosmosLatentVideo":   w("width", "height", "length", "batch_size"),
	"WanImageToVideo":          w("width", "height", "length", "batch_size"),
	"Wan22ImageToVideoLatent":  w("width", "height", "length", "batch_size"),
	"WanFirstLastFrameToVideo": w("width", "height", "length", "batch_size"),
	"WanFunInpaintToVideo":     w("width", "height", "length", "batch_size"),
	"LTXVImgToVideo":           wOpt(1, "width", "height", "length", "batch_size", "image_noise_scale"),
	"LTXVImgToVideoInplace":    w("strength", "bypass"),
	"LTXVConditioning":         w("frame_rate"),
	"LTXVPreprocess":           w("img_compression"),

	// Model patches.
	"ModelSamplingSD3":           w("shift"),
	"ModelSamplingAuraFlow":      w("shift"),
	"ModelSamplingFlux":          w("max_shift", "base_shift", "width", "height"),
	"ModelSamplingLTXV":          w("max_shift", "base_shift"),
	"ModelSamplingContinuousEDM": w("sampling", "sigma_max", "sigma_min"),
	"ModelSamplingDiscrete":      w("sampling", "zsnr"),

	// Pictures.
	"LoadImage":                w("image", "upload"),
	"LoadImageMask":            w("image", "channel", "upload"),
	"VAEDecode":                w(),
	"VAEEncode":                w(),
	"VAEDecodeTiled":           wOpt(2, "tile_size", "overlap", "temporal_size", "temporal_overlap"),
	"VAEEncodeTiled":           wOpt(2, "tile_size", "overlap", "temporal_size", "temporal_overlap"),
	"LatentUpscale":            w("upscale_method", "width", "height", "crop"),
	"LatentUpscaleBy":          w("upscale_method", "scale_by"),
	"ImageScale":               w("upscale_method", "width", "height", "crop"),
	"ImageScaleBy":             w("upscale_method", "scale_by"),
	"ImageScaleToTotalPixels":  wOpt(1, "upscale_method", "megapixels", "resolution_steps"),
	"ImageCrop":                w("width", "height", "x", "y"),
	"ImageUpscaleWithModel":    w(),
	"ResizeImagesByLongerEdge": w("longer_edge"),

	// Conditioning plumbing.
	"ConditioningZeroOut":          w(),
	"ConditioningSetTimestepRange": w("start", "end"),

	// Outputs.
	"SaveImage":          w("filename_prefix"),
	"PreviewImage":       w(),
	"SaveImageWebsocket": w(),
	"SaveAnimatedWEBP":   w("filename_prefix", "fps", "lossless", "quality", "method"),
	"SaveAnimatedPNG":    w("filename_prefix", "fps", "compress_level"),
	"SaveWEBM":           w("filename_prefix", "codec", "fps", "crf"),
	"SaveVideo":          w("filename_prefix", "format", "codec"),
	"CreateVideo":        w("fps"),

	// The nodes that only hold a value.
	"PrimitiveInt":             wOpt(1, "value", "-"),
	"PrimitiveFloat":           w("value"),
	"PrimitiveString":          w("value"),
	"PrimitiveStringMultiline": w("value"),
	"PrimitiveBoolean":         w("value"),
}

// widgetNames is the table of a class, and false when Veritmo has none for it.
func widgetNames(class string) (widgetSpec, bool) {
	s, ok := widgetTables[class]
	return s, ok
}
