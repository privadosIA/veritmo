// Package licence holds how a licence with conditions is described to a client before the person installs something that comes under it: its name,
// where to read it, whether it allows commercial use and a one-line summary. The server only describes; it never accepts a licence for anyone
// (see Acceptance for the licences that need the person's explicit yes).
package licence

// Commercial says whether a licence allows commercial use.
const (
	Yes        = "yes"
	Conditions = "conditions"
	No         = "no"
	Unknown    = "unknown"
)

// Terms is a licence as a client shows it, above the button that confirms an install.
type Terms struct {
	// ID is set where an acceptance is required: the value a client sends back as accept_licence once the person agrees.
	ID string `json:"id,omitempty"`
	// Name is the licence's name, URL where its text is and Summary its conditions in one line.
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"`
	Summary string `json:"summary,omitempty"`
	// SummaryES is the same line in Spanish: the one of es.go for a licence that has it, else the catalog's `commercial_note`; a client that reads Spanish shows it
	// before Summary.
	SummaryES string `json:"summary_es,omitempty"`
	// Commercial is yes, conditions, no or unknown.
	Commercial string `json:"commercial"`
	// Accepted says an acceptance was recorded on this server; omitted where none is required.
	Accepted *bool `json:"accepted,omitempty"`
	// Version is the version of the text the person accepts (its date), recorded with the acceptance; Territory, Policy and Request are set where the licence
	// limits where it may be used, has an acceptable-use policy of its own and says how to ask the licensor for a licence outside its territory: a client
	// shows them with the licence, so that the person accepts all of it together (the licensor asks Veritmo to pass these terms on to whoever uses the model).
	Version   string `json:"version,omitempty"`
	Territory string `json:"territory,omitempty"`
	Policy    string `json:"policy,omitempty"`
	PolicyURL string `json:"policy_url,omitempty"`
	Request   string `json:"request,omitempty"`
	// TerritoryES, PolicyES and RequestES are Territory, Policy and Request in Spanish, for the licences that have them (es.go), like SummaryES for Summary: a client that
	// reads Spanish shows them before the English ones. The English stays the text that counts.
	TerritoryES string `json:"territory_es,omitempty"`
	PolicyES    string `json:"policy_es,omitempty"`
	RequestES   string `json:"request_es,omitempty"`
}

// IdeogramNonCommercial is the id of the Ideogram Non-Commercial Model Agreement (Ideogram 4.6 dev), and MiniMaxH3Community that of the MiniMax H3
// Community License (the model's derivatives, like its Anime2Realism LoRA): catalog entries under them are downloaded only when the request carries the
// person's acceptance (modelcat.Entry.LicenceID). The text of each is read in docs/MODEL_LICENCES.md.
const (
	IdeogramNonCommercial = "ideogram-non-commercial"
	MiniMaxH3Community    = "minimax-h3-community"
)

// MiniMaxH3CommunityTerms are the terms of the MiniMax H3 Community License (2 August 2026), read from its text (docs/MODEL_LICENCES.md): the grant is
// only for the Applicable Territory, the world except the European Union, the United Kingdom, the Republic of Korea and the United States of America, and
// it does not allow using the works or their outputs outside it (V.4); anyone who gives others access to the works has to bind them to terms at least as
// protective as section V and the Acceptable Use Policy and tell them about it (V.2), which is why the acceptance carries all three.
var MiniMaxH3CommunityTerms = withSpanish(Terms{
	ID:         MiniMaxH3Community,
	Name:       "MiniMax H3 Community License",
	URL:        "https://huggingface.co/MiniMaxAI/MiniMax-H3/blob/main/LICENSE",
	Commercial: Conditions,
	Version:    "2026-08-02",
	Summary: "Free to use, including commercially under US$20M of yearly revenue (above that MiniMax's written authorization is needed), showing \"MiniMax H3\" in a " +
		"commercial product, and never using the model or its outputs to improve another AI model.",
	Territory: "Licensed only for the Applicable Territory: the whole world except the European Union, the United Kingdom, the Republic of Korea and the United " +
		"States of America. Using the model or its outputs in those places is not authorised unless MiniMax gives you a licence.",
	Policy: "Its Acceptable Use Policy (Exhibit A) bars, among other things, unlawful, harmful or deceptive use, exploiting minors, impersonating a person without " +
		"consent, publishing machine-generated content without saying so, circumventing safeguards and military use. Anyone who gives others access to the model " +
		"must bind them to terms at least as protective and keep safeguards and a way to report misuse (Veritmo's: the Report misuse issue template and the Reporting misuse section of its SECURITY.md).",
	PolicyURL: "https://huggingface.co/MiniMaxAI/MiniMax-H3/blob/main/LICENSE",
	Request: "Anyone in the European Union, the United Kingdom, South Korea or the United States who wants to use it can ask MiniMax for a licence with its " +
		"form: " + MiniMaxH3RequestURL + " (the licence itself invites them to contact MiniMax).",
})

// MiniMaxH3RequestURL is the form of MiniMax to ask for a licence of H3 (the owner's own was asked for there).
const MiniMaxH3RequestURL = "https://platform.minimax.io/h3-license"

// Krea2Community and FluxDevNonCommercial are the ids of the Krea 2 Community License and of the FLUX.1 [dev] Non-Commercial License (FLUX.1 Kontext [dev]).
// The original repositories of both ask for a click-through; the copies the catalog downloads (third-party conversions) do not, but the licences bind
// whoever downloads or uses the weights, so Veritmo asks for the acceptance itself.
const (
	Krea2Community       = "krea2-community"
	FluxDevNonCommercial = "flux-dev-non-commercial"
	// FluxNonCommercial is the FLUX Non-Commercial License v2.1 of the FLUX.2 [klein] 9B models (and so of what is built on them), a different text from
	// the one of FLUX.1 [dev].
	FluxNonCommercial = "flux-non-commercial"
)

// Krea2CommunityTerms are the terms of the Krea 2 Community License Agreement v.1 (22 June 2026) and its Acceptable Use Policy, read on 2026-12-11
// (docs/MODEL_LICENCES.md).
var Krea2CommunityTerms = withSpanish(Terms{
	ID:         Krea2Community,
	Name:       "Krea 2 Community License",
	URL:        "https://krea.ai/krea-2-licensing",
	Commercial: Conditions,
	Version:    "v.1 (2026-06-22)",
	Summary: "Free for personal use and for commercial use only while the yearly revenue of you and your affiliates is under US$1M (above it, an enterprise " +
		"licence from Krea). Whoever deploys it has to filter prohibited, harmful or unlawful content (4.2); Krea may end the licence on 30 days' notice and you " +
		"indemnify Krea.",
	Territory: "No place is excluded, but you must follow export-control and sanctions law: no use from comprehensively sanctioned places or by listed parties.",
	Policy: "Its Acceptable Use Policy applies to the model, its derivatives and the pictures: no child sexual abuse material, no non-consensual intimate images or " +
		"deepfakes of real people, no unlawful impersonation or election interference, no breach of others' rights, no military or mass-surveillance use, no " +
		"fraud, defamation, harassment or \"unlawful, obscene, or otherwise objectionable\" content, no circumventing safety measures, provenance or watermarks, " +
		"no passing pictures off as human-made; say they are AI-generated where the law requires. Veritmo does not use Krea 2 for pictures labelled for adults.",
	PolicyURL: "https://www.krea.ai/krea-2-use-policy",
})

// FluxDevNonCommercialTerms are the terms of the FLUX.1 [dev] Non-Commercial License v1.1.1, which covers FLUX.1 Kontext [dev] (docs/MODEL_LICENCES.md).
var FluxDevNonCommercialTerms = withSpanish(Terms{
	ID:         FluxDevNonCommercial,
	Name:       "FLUX.1 [dev] Non-Commercial",
	URL:        "https://huggingface.co/QuantStack/FLUX.1-Kontext-dev-GGUF/blob/main/LICENSE.md",
	Commercial: No,
	Version:    "v1.1.1",
	Summary: "The model is for non-commercial use only (any revenue-generating use or use in direct interaction with end users is not); its outputs may be used " +
		"for any purpose, but not to train or distil a model that competes with FLUX.1. Commercial use needs a licence from Black Forest Labs (Qwen-Image-Edit is Apache-2.0).",
	Territory: "Not to be used or downloaded from a comprehensively sanctioned jurisdiction or by a listed party, and not while hiding your location with a proxy.",
	Policy: "Its acceptable-use list bars military and surveillance use, biometric processing, infringing rights, unlawful content, child sexual abuse material and " +
		"non-consensual intimate images; outputs must be filtered or reviewed for unlawful or infringing content before they are shared, and AI-generated content disclosed where the law requires.",
	PolicyURL: "https://huggingface.co/QuantStack/FLUX.1-Kontext-dev-GGUF/blob/main/LICENSE.md",
})

// FluxNonCommercialTerms are the terms of the FLUX Non-Commercial License v2.1 (FLUX.2 [klein] 9B), read from its text on 2026-12-11 (docs/PRIVATE.md).
var FluxNonCommercialTerms = withSpanish(Terms{
	ID:         FluxNonCommercial,
	Name:       "FLUX Non-Commercial License",
	URL:        "https://github.com/black-forest-labs/flux2/blob/main/model_licenses/LICENSE-FLUX-NON-COMMERICAL",
	Commercial: No,
	Version:    "v2.1",
	Summary: "The model and what is built on it (derivatives, fine-tunes) are for non-commercial use only: no revenue-generating use, no use in direct interaction " +
		"with end users, no payment of any kind arising from it (so renting the service of a fine-tune does not make it commercial); it also bars using any data the " +
		"model produces for commercial or production purposes. Outputs may not be used to train a model that competes with FLUX. Commercial use needs a licence from Black Forest Labs.",
	Territory: "Not to be used or downloaded from a comprehensively sanctioned jurisdiction or by a listed party, and not while hiding your location with a proxy.",
	Policy: "Whoever uses it must filter the content or review the outputs for unlawful or infringing content before they are shared, and disclose AI-generated content " +
		"where the law requires. Barred: military and surveillance use, biometric processing, infringing others' rights (publicity, digital replicas), fraud, " +
		"child sexual abuse material and non-consensual intimate images; its usage policy also bars depicting a real person in a sexual way without their verified consent.",
	PolicyURL: "https://bfl.ai/legal/usage-policy",
})

// Known are the terms of the licences that carry more than a catalog entry says, by id: a catalog entry under one of them is described with them.
func Known(id string) (Terms, bool) {
	switch id {
	case MiniMaxH3Community:
		return MiniMaxH3CommunityTerms, true
	case Krea2Community:
		return Krea2CommunityTerms, true
	case FluxDevNonCommercial:
		return FluxDevNonCommercialTerms, true
	case FluxNonCommercial:
		return FluxNonCommercialTerms, true
	case AceMusicFlashCommunity:
		return AceMusicFlashCommunityTerms, true
	case Yue2NonCommercial:
		return Yue2NonCommercialTerms, true
	case NvidiaOpenModel:
		return NvidiaOpenModelTerms, true
	case Llama3Community:
		return Llama3CommunityTerms, true
	case StabilityCommunity:
		return StabilityCommunityTerms, true
	}
	return Terms{}, false
}

// NvidiaOpenModel is the id of the NVIDIA Open Model License (the motion model of the written movements) and Llama3Community that of the Meta Llama 3
// Community License (its text encoder). The copies the catalog downloads are third-party conversions with no click-through, and the licences bind
// whoever uses the weights, so Veritmo asks for the acceptance itself. The text of each is read in docs/MODEL_LICENCES.md.
const (
	NvidiaOpenModel = "nvidia-open-model"
	Llama3Community = "llama3-community"
)

// NvidiaOpenModelTerms are the terms of the NVIDIA Open Model License (last modified 2025-10-24).
var NvidiaOpenModelTerms = withSpanish(Terms{
	ID:         NvidiaOpenModel,
	Name:       "NVIDIA Open Model License",
	URL:        "https://www.nvidia.com/en-us/agreements/enterprise-software/nvidia-open-model-license/",
	Commercial: Conditions,
	Version:    "2025-10-24",
	Summary: "Commercial use is allowed and NVIDIA claims nothing over what comes out, which is yours to answer for. Whoever passes the model on gives this agreement " +
		"and its attribution. Circumventing a safeguard of the model ends the rights.",
	Policy:    "Its use must be consistent with NVIDIA's Trustworthy AI terms: nothing unlawful, no illegal surveillance or biometrics, no harassment or deception.",
	PolicyURL: "https://www.nvidia.com/en-us/agreements/trustworthy-ai/terms/",
})

// Llama3CommunityTerms are the terms of the Meta Llama 3 Community License (18 April 2024).
var Llama3CommunityTerms = withSpanish(Terms{
	ID:         Llama3Community,
	Name:       "Meta Llama 3 Community License",
	URL:        "https://github.com/meta-llama/llama3/blob/main/LICENSE",
	Commercial: Conditions,
	Version:    "2024-04-18",
	Summary: "Built with Meta Llama 3. Free to use, including commercially, below 700 million monthly users. A product that uses it says \"Built with Meta Llama 3\"; " +
		"neither the model nor what it gives may be used to improve another large language model.",
	Policy: "Its Acceptable Use Policy bars, among other things, unlawful or violent use, harm to children, harassment, military use and weapons, deception and saying " +
		"its outputs are made by a person.",
	PolicyURL: "https://github.com/meta-llama/llama3/blob/main/USE_POLICY.md",
})

// StabilityCommunity is the id of the Stability AI Community License, the one acceptance this program asks for explicitly: Stable Fast 3D, its port and
// its weights are under it.
const StabilityCommunity = "stability-community"

// StabilityCommunityTerms are the terms of Stable Fast 3D.
var StabilityCommunityTerms = withSpanish(Terms{
	ID:         StabilityCommunity,
	Name:       "Stability AI Community License",
	URL:        "https://stability.ai/community-license-agreement",
	Commercial: Conditions,
	Summary: "Free for research and non-commercial use and for commercial use by people and organisations under US$1M of yearly revenue, " +
		"who register with Stability AI; above that, a licence from Stability AI. Attribution is asked, and the weights need a Hugging Face account that accepted it.",
})

// AceMusicFlashCommunity is the id of the ACE Music v1 Flash Community License Agreement (TimeDomain, Inc.), and Yue2NonCommercial that of YuE2's CC BY-NC 4.0:
// the catalog entries of the three music engines of audio.cpp (add-cpp-music-engines) are downloaded only when the request carries the person's acceptance.
// Stable Audio 3 is under StabilityCommunity. The text of each is read in docs/MODEL_LICENCES.md.
const (
	AceMusicFlashCommunity = "ace-music-v1-flash-community"
	Yue2NonCommercial      = "yue2-cc-by-nc"
)

// AceMusicFlashCommunityTerms are the terms of the ACE Music v1 Flash Community License Agreement, read from its text on 2026-12-17 (its Acceptable Use Policy
// was revised on 2026-12-08): commercial use is free under US$500,000 of yearly revenue, offering the model to others as a music generation service needs a
// written licence whatever the revenue (section 4.3), and a product that uses it shows "ACE Music" linked to acemusic.ai (section 3). Veritmo run on a server open
// to other hosts is that kind of service, which is why the person is told.
var AceMusicFlashCommunityTerms = withSpanish(Terms{
	ID:         AceMusicFlashCommunity,
	Name:       "ACE Music v1 Flash Community License Agreement",
	URL:        "https://huggingface.co/ACE-Music/ACE-Music-V1-Flash/blob/main/LICENSE",
	Commercial: Conditions,
	Version:    "2026-12-08",
	Summary: "Free to use, including commercially, until the yearly revenue of you and your affiliates passes US$500,000 (then tell ACE Music within 30 days and get a written licence " +
		"within 90). Offering it to others as a music generation service (an API, or a site or app built mainly to make music from what people give it) needs a written " +
		"licence from ACE Music whatever your revenue; music made inside a product whose main purpose is something else, or finished work delivered to a client, does not. " +
		"A product that uses it shows the text \"ACE Music\" linked to https://acemusic.ai. Never use the model or its outputs to train another AI model.",
	Policy: "Its Acceptable Use Policy (Exhibit A, revised 2026-12-08) bars imitating a real, identifiable singer or artist without their consent, presenting an output as " +
		"the work of a real person, sexual content with minors, terrorism, hatred, harassment and defamation, deception in elections or public health, unlawful use of personal " +
		"data, weapons and military use. Anyone who is given access must be bound to terms at least as protective.",
	PolicyURL: "https://huggingface.co/ACE-Music/ACE-Music-V1-Flash/blob/main/LICENSE",
})

// Yue2NonCommercialTerms are the terms of YuE2-3B's weights, Creative Commons Attribution-NonCommercial 4.0 (docs/MODEL_LICENCES.md): no commercial use, with
// attribution. The authors' separate permission that lets individual creators sell their own songs is theirs to give: Veritmo does not grant it.
var Yue2NonCommercialTerms = withSpanish(Terms{
	ID:         Yue2NonCommercial,
	Name:       "CC BY-NC 4.0 (YuE2 weights)",
	URL:        "https://creativecommons.org/licenses/by-nc/4.0/",
	Commercial: No,
	Version:    "4.0",
	Summary: "Non-commercial only, with attribution: you may use the songs for yourself and share them, but not sell them or use them in a business. The authors of YuE2 " +
		"give individual creators a separate permission to sell their own songs; ask them for it, Veritmo does not grant it.",
})
