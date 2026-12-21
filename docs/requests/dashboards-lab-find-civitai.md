# Request to dashboards-lab: choose where to look for a missing file (Hugging Face / Civitai)

From the server (change `find-models-on-civitai`). It adds to «Buscar» of the open-file dialog (`POST /api/import/find`).

- **A choice of site**: next to «Buscar» / «Buscar todos», a selector **«Automático · Hugging Face · Civitai · Los dos»**. It is sent as `sources`: automático = field absent (Hugging Face and, for the files it has nothing for, Civitai); Hugging Face = `["huggingface"]`; Civitai = `["civitai"]`; los dos = `["huggingface", "civitai"]` (each site gives its own list, Hugging Face first).
- **The public edition does not download from Civitai**: there the server answers an empty list and a `note` for a named Civitai and never searches it automatically. Do not offer «Civitai» / «Los dos» when the `edition` of the environment report (`GET /api/environment`) is `public`; if you cannot tell, show the `note`.
- **Each suggestion has `source`** (`huggingface` or `civitai`): show the site's name on it. A Civitai one also has `page` (link «ver el modelo y su licencia»: the real licence is there, the `licence` text only says it is unknown), `type` (Checkpoint, LORA…), `adult` (show the +18 tag the dashboard already has), `sha256` (informational) and `needs_key: true`: say «necesita tu clave de Civitai» and, if the key is not set in Settings, link to where it is set. A censored server never sends `adult` ones.
- Choosing a suggestion is the same as before: its `url` goes as `urls` to `POST /api/import/plan`; the file comes back with `token: "civitai"` and installing it without the key is skipped with the reason.
- The `note` of a file can now hold the notes of both sites (joined by `;`): show it as it is.
