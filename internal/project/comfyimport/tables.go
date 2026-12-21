package comfyimport

// The node table. A class_type is looked up here by name; nothing about a node is ever executed.

// loader describes a node that names model files: the inputs that hold the file names, the role and the models folder it implies.
type loader struct {
	role   string
	folder string
	keys   []string
	// gguf marks the custom GGUF loaders, read like the core ones with a note.
	gguf bool
}

var loaders = map[string]loader{
	"CheckpointLoaderSimple":    {role: RoleCheckpoint, folder: "checkpoints", keys: []string{"ckpt_name"}},
	"CheckpointLoader":          {role: RoleCheckpoint, folder: "checkpoints", keys: []string{"ckpt_name"}},
	"ImageOnlyCheckpointLoader": {role: RoleCheckpoint, folder: "checkpoints", keys: []string{"ckpt_name"}},
	"UNETLoader":                {role: RoleDiffusionModel, folder: "diffusion_models", keys: []string{"unet_name"}},
	"DiffusionModelLoader":      {role: RoleDiffusionModel, folder: "diffusion_models", keys: []string{"unet_name"}},
	"UnetLoaderGGUF":            {role: RoleDiffusionModel, folder: "diffusion_models", keys: []string{"unet_name"}, gguf: true},
	"UnetLoaderGGUFAdvanced":    {role: RoleDiffusionModel, folder: "diffusion_models", keys: []string{"unet_name"}, gguf: true},
	"CLIPLoader":                {role: RoleTextEncoder, folder: "text_encoders", keys: []string{"clip_name"}},
	"DualCLIPLoader":            {role: RoleTextEncoder, folder: "text_encoders", keys: []string{"clip_name1", "clip_name2"}},
	"TripleCLIPLoader":          {role: RoleTextEncoder, folder: "text_encoders", keys: []string{"clip_name1", "clip_name2", "clip_name3"}},
	"QuadrupleCLIPLoader":       {role: RoleTextEncoder, folder: "text_encoders", keys: []string{"clip_name1", "clip_name2", "clip_name3", "clip_name4"}},
	"CLIPLoaderGGUF":            {role: RoleTextEncoder, folder: "text_encoders", keys: []string{"clip_name"}, gguf: true},
	"DualCLIPLoaderGGUF":        {role: RoleTextEncoder, folder: "text_encoders", keys: []string{"clip_name1", "clip_name2"}, gguf: true},
	"TripleCLIPLoaderGGUF":      {role: RoleTextEncoder, folder: "text_encoders", keys: []string{"clip_name1", "clip_name2", "clip_name3"}, gguf: true},
	"QuadrupleCLIPLoaderGGUF":   {role: RoleTextEncoder, folder: "text_encoders", keys: []string{"clip_name1", "clip_name2", "clip_name3", "clip_name4"}, gguf: true},
	"VAELoader":                 {role: RoleVAE, folder: "vae", keys: []string{"vae_name"}},
	"LoraLoader":                {role: RoleLoRA, folder: "loras", keys: []string{"lora_name"}},
	"LoraLoaderModelOnly":       {role: RoleLoRA, folder: "loras", keys: []string{"lora_name"}},
	"UpscaleModelLoader":        {role: RoleUpscale, folder: "upscale_models", keys: []string{"model_name"}},
	"CLIPVisionLoader":          {role: RoleClipVision, folder: "clip_vision", keys: []string{"clip_name"}},
}

// samplers are the nodes that sample a latent.
var samplers = map[string]bool{
	"KSampler": true, "KSamplerAdvanced": true, "SamplerCustom": true, "SamplerCustomAdvanced": true,
}

// sigmaNodes give a custom sampler its steps (and sometimes its scheduler); the splitters are only followed.
var sigmaNodes = map[string]bool{
	"BasicScheduler": true, "KarrasScheduler": true, "ExponentialScheduler": true, "PolyexponentialScheduler": true, "VPScheduler": true,
	"SDTurboScheduler": true, "LTXVScheduler": true, "AlignYourStepsScheduler": true, "BetaSamplingScheduler": true, "LaplaceScheduler": true,
	"GITSScheduler": true, "Flux2Scheduler": true, "ManualSigmas": true,
}

var sigmaSplitters = map[string]bool{"SplitSigmas": true, "FlipSigmas": true, "SplitSigmasDenoise": true}

// samplerSupport are the nodes a custom sampler reads its seed, sampler name and guidance from.
var samplerSupport = map[string]bool{
	"KSamplerSelect": true, "RandomNoise": true, "DisableNoise": true, "CFGGuider": true, "BasicGuider": true, "DualCFGGuider": true,
}

// textEncoders are the nodes whose text is the prompt, with the name of the input that holds it.
var textEncoders = map[string]string{
	"CLIPTextEncode": "text", "CLIPTextEncodeFlux": "t5xxl", "CLIPTextEncodeSDXL": "text_g",
}

// latentBase are the nodes a sampling starts from: the size, and for the video ones the frames and the pictures they start from.
// family is "wan", "ltx" or "" when it is not a family of its own; video says that the graph makes a clip.
type latentBase struct {
	video  bool
	family string
	// first and last are the inputs that hold the first and the last picture.
	first, last string
}

var latentBases = map[string]latentBase{
	"EmptyLatentImage":         {},
	"EmptySD3LatentImage":      {},
	"EmptyFlux2LatentImage":    {},
	"EmptyHunyuanLatentVideo":  {video: true},
	"EmptyLTXVLatentVideo":     {video: true, family: "ltx"},
	"EmptyMochiLatentVideo":    {video: true},
	"EmptyCosmosLatentVideo":   {video: true},
	"WanImageToVideo":          {video: true, family: "wan", first: "start_image"},
	"Wan22ImageToVideoLatent":  {video: true, family: "wan", first: "start_image"},
	"WanFirstLastFrameToVideo": {video: true, family: "wan", first: "start_image", last: "end_image"},
	"WanFunInpaintToVideo":     {video: true, family: "wan", first: "start_image", last: "end_image"},
	"LTXVImgToVideo":           {video: true, family: "ltx", first: "image"},
	// Read for their size and length only: what they add (control video, camera, references) is not translated, so they are not in `known`.
	"WanVaceToVideo":           {video: true, family: "wan"},
	"WanFunControlToVideo":     {video: true, family: "wan", first: "start_image"},
	"WanCameraImageToVideo":    {video: true, family: "wan", first: "start_image"},
	"WanPhantomSubjectToVideo": {video: true, family: "wan"},
	"WanTrackToVideo":          {video: true, family: "wan", first: "start_image"},
	"WanSoundImageToVideo":     {video: true, family: "wan", first: "ref_image"},
}

// encoders turn a picture into a latent (an image-to-image start).
var encoders = map[string]bool{"VAEEncode": true, "VAEEncodeTiled": true}

// latentUpscales are the passes that resize a latent between two samplers (a hires fix).
var latentUpscales = map[string]bool{"LatentUpscale": true, "LatentUpscaleBy": true}

// imageUpscales are the passes that resize the picture after the decode.
var imageUpscales = map[string]bool{
	"ImageScale": true, "ImageScaleBy": true, "ImageScaleToTotalPixels": true, "ImageUpscaleWithModel": true,
}

// videoLoaders load a video the person has (Video Helper Suite): it is asked for as the scene's input video. The value is the input that names the file.
var videoLoaders = map[string]string{"LoadVideo": "file", "VHS_LoadVideo": "video", "VHS_LoadVideoPath": "video", "VHS_LoadVideoFFmpeg": "video", "VHS_LoadVideoFFmpegPath": "video"}

// imageSetLoaders load a folder of pictures (Video Helper Suite): the frames are asked for as input pictures. The value is the input that names the folder.
var imageSetLoaders = map[string]string{"VHS_LoadImages": "directory", "VHS_LoadImagesPath": "directory"}

// ipAdapterLoaders are the IP-Adapter nodes that take a picture as reference: the picture is asked for and the effect is reported.
var ipAdapterImage = map[string]string{
	"IPAdapter": "image", "IPAdapterAdvanced": "image", "IPAdapterBatch": "image", "IPAdapterTiled": "image", "IPAdapterTiledBatch": "image",
	"IPAdapterStyleComposition": "image", "IPAdapterFaceID": "image", "IPAdapterStyleCompositionBatch": "image",
}

// imagePassThrough are the nodes between a LoadImage and what uses it that only prepare the picture.
var imagePassThrough = map[string]bool{
	"ImageScale": true, "ImageScaleBy": true, "ImageScaleToTotalPixels": true, "ImageCrop": true, "LTXVPreprocess": true,
	"ResizeImageMaskNode": true, "ResizeImagesByLongerEdge": true, "ImageResizeKJ": true, "ImageResizeKJv2": true, "GetVideoComponents": true,
}

// inplaceVideo are the nodes that put a picture into the first frames of a video latent that comes from an empty one (LTX 2.x image to video): the
// latent goes through them (input "latent") and the start picture is their "image".
var inplaceVideo = map[string]bool{"LTXVImgToVideoInplace": true}

// fpsKeys are the output nodes that carry the frame rate, with the name of the input.
var fpsKeys = map[string]string{
	"CreateVideo": "fps", "SaveAnimatedWEBP": "fps", "SaveAnimatedPNG": "fps", "SaveWEBM": "fps", "VHS_VideoCombine": "frame_rate",
}

// outputs are the nodes the graph is walked back from.
var outputs = map[string]bool{
	"SaveImage": true, "PreviewImage": true, "SaveAnimatedWEBP": true, "SaveAnimatedPNG": true, "SaveVideo": true, "SaveWEBM": true,
	"VHS_VideoCombine": true, "SaveImageWebsocket": true, "SaveImageAdvanced": true,
}

// videoNodes say, when the graph has them, that it makes a clip.
var videoNodes = map[string]bool{
	"SaveAnimatedWEBP": true, "SaveAnimatedPNG": true, "SaveVideo": true, "SaveWEBM": true, "VHS_VideoCombine": true, "CreateVideo": true,
}

// primitives only hold a value; a link to one is read through.
var primitives = map[string]bool{
	"PrimitiveNode": true, "PrimitiveInt": true, "PrimitiveFloat": true, "PrimitiveString": true, "PrimitiveStringMultiline": true,
	"PrimitiveBoolean": true,
}

// plumbing are the nodes that change nothing Veritmo has a setting for: they are never reported.
var plumbing = map[string]bool{
	"VAEDecode": true, "VAEDecodeTiled": true, "VAEEncode": true, "VAEEncodeTiled": true, "PreviewImage": true, "SaveImage": true,
	"SaveImageWebsocket": true, "Reroute": true, "Note": true, "MarkdownNote": true, "ModelSamplingSD3": true, "ModelSamplingAuraFlow": true,
	"ModelSamplingFlux": true, "ModelSamplingLTXV": true, "ModelSamplingContinuousEDM": true, "ModelSamplingDiscrete": true,
	"CLIPSetLastLayer": true, "FluxGuidance": true, "CLIPVisionEncode": true, "LoadImage": true, "CreateVideo": true, "SaveVideo": true,
	"SaveWEBM": true, "SaveAnimatedWEBP": true, "SaveAnimatedPNG": true, "VHS_VideoCombine": true,
	"ConditioningZeroOut": true, "ConditioningSetTimestepRange": true,
	"LTXVConditioning": true,
	// Nodes that only show, save or describe something (the previews, the file savers and the video information of Video Helper Suite): they change
	// no setting Veritmo has.
	"PreviewAny": true, "ImageCompare": true, "MaskPreview": true, "SaveText": true, "SaveGLB": true, "Save3DAdvanced": true, "SaveAudioAdvanced": true,
	"SaveSVGNode": true, "SaveImageAdvanced": true, "VHS_VideoInfo": true, "VHS_VideoInfoSource": true, "VHS_VideoInfoLoaded": true,
	"SetNode": true, "GetNode": true,
	// The audio side of LTX 2.x: the model makes its own soundtrack, which Veritmo's engine makes too.
	"LTXVSeparateAVLatent": true, "LTXVConcatAVLatent": true, "LTXVAudioVAEDecode": true, "LTXVEmptyLatentAudio": true, "VAEDecodeAudio": true,
	"LTXVCropGuides": true,
}

// coreUnsupported are core ComfyUI nodes that are not translated: the report calls them "node" and the others "custom node".
var coreUnsupported = map[string]bool{
	"ControlNetApply": true, "ControlNetApplyAdvanced": true, "ControlNetApplySD3": true, "ControlNetLoader": true, "DiffControlNetLoader": true,
	"SetLatentNoiseMask": true, "VAEEncodeForInpaint": true, "InpaintModelConditioning": true, "ConditioningCombine": true,
	"ConditioningConcat": true, "ConditioningAverage": true, "ConditioningSetArea": true, "ConditioningSetAreaPercentage": true,
	"ConditioningSetMask": true, "GLIGENTextBoxApply": true, "unCLIPConditioning": true, "StyleModelLoader": true, "StyleModelApply": true,
	"HypernetworkLoader": true, "LatentComposite": true, "LatentBlend": true, "ImageBatch": true, "ImageCompositeMasked": true,
	"LoadImageMask": true, "ImageToMask": true, "MaskToImage": true, "WanVaceToVideo": true, "WanFunControlToVideo": true,
	"WanCameraImageToVideo": true, "WanPhantomSubjectToVideo": true, "WanTrackToVideo": true, "WanSoundImageToVideo": true,
}

// samplerNames maps ComfyUI's sampler_name to the name sd.cpp (Veritmo's renderer) takes. A name that is not here has no equivalent.
var samplerNames = map[string]string{
	"euler": "euler", "euler_ancestral": "euler_a", "heun": "heun", "dpm_2": "dpm2", "dpmpp_2s_ancestral": "dpm++2s_a",
	"dpmpp_2m": "dpm++2m", "lcm": "lcm", "ipndm": "ipndm", "ipndm_v": "ipndm_v", "ddim": "ddim_trailing",
}

// known says that a class is understood: it is read, or it changes nothing. Everything else that the output depends on is reported.
var known = map[string]bool{}

func init() {
	for _, m := range []map[string]bool{samplers, sigmaNodes, sigmaSplitters, samplerSupport, encoders, latentUpscales, imageUpscales, imagePassThrough, plumbing, primitives, inplaceVideo} {
		for c := range m {
			known[c] = true
		}
	}
	for c := range loaders {
		known[c] = true
	}
	for c := range textEncoders {
		known[c] = true
	}
	for c := range videoLoaders {
		known[c] = true
	}
	for c := range imageSetLoaders {
		known[c] = true
	}
	for c := range latentBases {
		if !coreUnsupported[c] {
			known[c] = true
		}
	}
}
