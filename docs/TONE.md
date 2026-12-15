# The voice of the installation

Installing Veritmo is a long, nervous moment: big downloads, drivers, compiling, waiting. The installation talks to you like a person, close, a bit funny and a bit odd. The line we hold to is
*"we are not good, but we are funny"* (in Spanish, *"no somos buenos pero sí unos cachondos, de graciosos"*).

This page is the rulebook for whoever writes or reviews a text of the installation: the setup page and its wizard, the output of `veritmo setup --unattended` and `veritmo service`, the install and
build scripts of the components and the Proxmox script ([PROXMOX.md](PROXMOX.md)). The texts that carry a joke are listed in [tone-catalogue.json](tone-catalogue.json), and a test reads it.

## Where humor goes

- **Welcomes** ("Hi! I am going to build you a light container…").
- **Waits**: the long ones, where a smile helps ("giving the container a coffee while it waits for its network").
- **Successes and summaries** ("Done! Veritmo is up and working").
- **Empty states and the little hints** under a screen.
- **The login banner** of the Proxmox container, and the thanks.

At most **one joke per screen or per step**, and never two in a row.

## Where humor never goes

Errors, warnings about anything **irreversible** (a removal, a deletion, an overwrite), **licences**, **Secure Boot**, **drivers**, **security** and **permissions**. Those are written plainly and in full. A text
*near* one of them may be light; the message itself never is. The test checks it: no serious text may contain a joke of the catalogue.

## How a joke is written

1. **The fact comes first, the joke after.** "It takes a few minutes and it is not stuck: it is just thinking about life." Never the other way round.
2. **Never at the cost of the person**: not their hardware, not their experience, not their choices. A machine that is too small gets the plain truth about what does not fit and why.
3. **No double meanings** and nothing that could upset someone. Pop-culture winks are fine (the Knights Who Say Ni want a shrubbery); a joke that needs a second reading is not.
4. **Short.** If it needs explaining, it is too long.
5. **Waits are announced**: a step that can take minutes says it takes a while, that it is not stuck, and shows progress.
6. **Machine-readable output is untouched**: JSON, API fields, exit codes, `--status` and anything a program reads carry no humor.

## How a joke crosses into English

Every text with humor exists in Spanish **and** English. A joke is **written** for each language, not translated word by word. If a joke only works in Spanish, it is replaced in English or explained in a few
words (*"cachondos in Spanish, which sounds better there"*). The check: would a person who does not speak Spanish smile, or at least understand?

## For the reviewer

- [ ] The first clause of the text gives the fact.
- [ ] One joke at most, and none in a serious zone.
- [ ] Spanish and English both exist, and the English stands on its own.
- [ ] Nothing at the cost of the person, nothing with a double meaning.
- [ ] A new text with humor is added to [tone-catalogue.json](tone-catalogue.json).

See also the [thanks](THANKS.md): they are the heart of this tone.
