# Request for dashboards-lab: the licence of MiniMax H3 is accepted whole

From veritmo, 2026-12-11 (change `h3-licence-territory`). The server now asks for an explicit acceptance of the MiniMax H3 Community License before any H3
model is downloaded, like Ideogram 4.6's.

## What changed in the API

- The three H3 catalog entries (`video-minimax-h3-ref2va-q4`, `video-minimax-h3-fl2va-q4` and the LoRA `video-minimax-h3-anime2realism-lora`) carry
  `licence_id: "minimax-h3-community"` and a `licence` whose `LicenceTerms` has four new optional fields next to `name`, `url`, `summary`, `commercial` and
  `accepted`: **`version`** (`2026-08-02`), **`territory`** (where it applies: the world except the European Union, the United Kingdom, South Korea and the
  United States), **`policy`** + **`policy_url`** (its acceptable-use policy) and **`request`** (how someone in those places can ask MiniMax for a licence).
- `POST /api/downloads` of one of those entries without `accept_licence: "minimax-h3-community"` is refused (400, reason `licence_acceptance_required`) with the
  whole text in the message; with it, the acceptance is recorded with the version of the text and the client's label.
- `GET /api/generation/options`: the H3 options (`h3-full`, `h3-draft`, `h3-ref`, `h3-ref-draft`) are `available: false` with a `reason` that names the
  territories and how to accept, while H3 is installed but not accepted; the default then goes to Wan or LTX. The *extend* tool does the same.
- A project that names `defaults.animate.engine: minimax-h3` is refused at launch (422) until the licence is accepted.

## What the dashboard should do

- In the dialog that confirms an H3 download, show **all three parts together** next to the checkbox, not only `summary`: the licence (name, `version`, link),
  the `territory` sentence and the acceptable-use `policy` (link `policy_url`), plus the `request` sentence. The person accepts them together; the checkbox text
  should say so ("I accept the licence, its acceptable-use policy and the territory conditions"). This is not optional: MiniMax asks Veritmo to pass these terms
  on to whoever installs H3 and to tell them the restrictions.
- Where an H3 option is shown unavailable, show `reason` as it is: it already says what to do.
- Do not preselect or default H3 anywhere; the server does not either.

Nothing else changes for the screens that already handle `accept_licence` for Ideogram.

## Update 2026-12-11: Krea 2 and FLUX.1 Kontext need the acceptance too, and the MiniMax form

- `krea2-turbo-q4` (`licence_id: "krea2-community"`) and `image-edit-flux-kontext-q4` (`licence_id: "flux-dev-non-commercial"`) now come with the same `licence`
  fields (`version`, `territory`, `policy`, `policy_url`) and `POST /api/downloads` refuses them without `accept_licence`. Show their licence the way
  you show H3's. In `GET /api/generation/options` (`image_models`) a model whose licence was not accepted is `available: false` with the licence in `reason`;
  show the reason (it says which licence to accept).
- The `request` of the H3 licence is now a sentence that ends with the form: <https://platform.minimax.io/h3-license>; show it as a link.
- The catalog entry has a new field `no_adult` (Krea 2): the model is not used for anything labelled `adult`; a request for it with `adult: true` is refused, so
  hide it from the model picker when the project or the picture is labelled for adults (Ideogram 4.6, `family: "ideogram4"`, is the same).


## Update 2026-12-11 (later): the private models carry licences too

- The same acceptance applies to the private catalog (it only shows in the private edition): `krea2-intorealism-v4-fp8` and `krea2-intorealism-v5-q8` are fine-tunes of
  Krea 2, so they carry `licence_id: "krea2-community"` and `no_adult: true`; Lust (`flux2-klein-lust-fp8`, Flux.2 Klein 9B) carries
  `licence_id: "flux-non-commercial"` (FLUX Non-Commercial License v2.1: non-commercial only, derivatives included, not even by renting the service). Show the
  licence fields and ask for the acceptance exactly as for the others; `GET /api/generation/options` lists them `available: false` with the reason until accepted.
- Nothing else changes in the API: `licence.accepted` tells whether this server already has the acceptance.
