package musicmotion

import "regexp"

// reVectorModel finds the script a vector part carries: the drawing made in the vector editor is kept inside the fragment, as the JSON of a
// <script data-vector-model>. That is the only sign there is: neither the manifest nor the list says it.
var reVectorModel = regexp.MustCompile(`(?is)<script\b[^>]*\bdata-vector-model\b[^>]*>`)

// IsVector says the part is one drawn in the vector editor: its fragment has a <script data-vector-model>. Whether the model inside is valid is
// not looked at here: the editor checks it when it opens the part.
func (p Part) IsVector() bool { return reVectorModel.MatchString(p.Fragment) }
