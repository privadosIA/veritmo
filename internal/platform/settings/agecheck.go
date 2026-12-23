package settings

import "time"

// agecheck.go: which model judges the age in the descriptions, and the models that passed the age test on this installation (openspec change
// choose-age-check-model). What may judge is decided by internal/assistant/describe; here it is only kept.

// AgeModelRef names a model of a provider; an empty provider is the built-in Ollama.
type AgeModelRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// ProviderID is the provider of the reference, the built-in one when it names none.
func (r AgeModelRef) ProviderID() string {
	if r.Provider == "" {
		return BuiltinID
	}
	return r.Provider
}

// AgeVerification is a model that passed the age test here: the exact file when the provider says which it is (Digest), else the provider, its address
// and the name, for a time. Right and Of are how many of the answers were right.
type AgeVerification struct {
	Provider string    `json:"provider"`
	Address  string    `json:"address"`
	Model    string    `json:"model"`
	Digest   string    `json:"digest,omitempty"`
	At       time.Time `json:"at"`
	Right    int       `json:"right"`
	Of       int       `json:"of"`
}

// ChosenAgeModel is the model the person chose to judge the age; false when it is left automatic.
func ChosenAgeModel() (AgeModelRef, bool) {
	if c := Load().AgeCheckModel; c != nil && c.Model != "" {
		return *c, true
	}
	return AgeModelRef{}, false
}

// SetAgeModel saves the choice; an empty model leaves it automatic.
func SetAgeModel(ref AgeModelRef) error {
	mu.Lock()
	defer mu.Unlock()
	f, err := ReadFile()
	if err != nil {
		return err
	}
	f.AgeCheckModel = nil
	if ref.Model != "" {
		ref.Provider = ref.ProviderID()
		f.AgeCheckModel = &ref
	}
	return Save(f)
}

// AgeVerifications are the models that passed the age test here.
func AgeVerifications() []AgeVerification { return Load().AgeVerified }

// SetAgeVerification keeps the result of a test: with passed false, what was kept of that model of that provider is forgotten.
func SetAgeVerification(v AgeVerification, passed bool) error {
	mu.Lock()
	defer mu.Unlock()
	f, err := ReadFile()
	if err != nil {
		return err
	}
	var keep []AgeVerification
	for _, o := range f.AgeVerified {
		if o.Provider != v.Provider || o.Model != v.Model {
			keep = append(keep, o)
		}
	}
	if passed {
		keep = append(keep, v)
	}
	f.AgeVerified = keep
	return Save(f)
}
