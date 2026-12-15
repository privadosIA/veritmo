# Security policy

## Reporting a vulnerability

Please do not open a public issue for a security problem. Use the private report of this repository instead: **Security** tab, then **Report a vulnerability** (or <https://github.com/privadosIA/veritmo/security/advisories/new>).

Say what is affected, how to repeat it and, if you can, what you think the impact is. The repository is maintained by one person in their free time, so there is no promised response time; a report is read as soon as possible.

## Reporting misuse

Some models Veritmo runs come with a licence and an acceptable-use policy that Veritmo passes on to whoever installs them (MiniMax H3's, for example: see [docs/MODEL_LICENCES.md](docs/MODEL_LICENCES.md)). If you think a model that runs in Veritmo is being used in a way those forbid, or that one of Veritmo's own checks is being got round, open an issue with the **Report misuse** template (the *Issues* tab, *New issue*). It asks what you saw, which model or check it concerns and how Veritmo comes into it. Please do not put personal data, private images or the harmful content itself in it: describe it and say where it can be seen. If you would rather not make it public, use the private report above.

What happens with it: it is read and checked; if it shows a gap in Veritmo (a check that can be got round, a warning that is missing) it is fixed like any other defect; and a report about the *outputs* of MiniMax H3 that concerns its licence is passed to MiniMax, because that licence asks for a way to report suspected violations and for them to be acted on.

## Supported version

Only the last commit of `main`.
