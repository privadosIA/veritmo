# La voz de la instalación

Instalar Veritmo es un momento largo y nervioso: descargas enormes, drivers, compilar, esperar. La instalación te habla como una persona: cercana, algo graciosa y algo rara. La línea que mantenemos es
*«no somos buenos pero sí unos cachondos, de graciosos»* (en inglés, *"we are not good, but we are funny"*).

Esta página es el reglamento para quien escribe o revisa un texto de la instalación: la página del asistente y su asistente paso a paso, la salida de `veritmo setup --unattended` y `veritmo service`, los scripts de
instalación y compilación de los componentes y el script de Proxmox ([PROXMOX.es.md](PROXMOX.es.md)). Los textos que llevan un chiste están en [tone-catalogue.json](tone-catalogue.json), y un test los lee.

## Dónde va el humor

- **Bienvenidas** («¡Hola! Voy a montarte un contenedor ligero…»).
- **Esperas**: las largas, donde una sonrisa ayuda («dándole un café al contenedor mientras espera a que le llegue la red»).
- **Éxitos y resúmenes** («¡Listo! Veritmo ya está currando»).
- **Estados vacíos** y las pistas pequeñas bajo una pantalla.
- **El cartel de entrada** del contenedor de Proxmox, y los agradecimientos.

Como mucho **un chiste por pantalla o por paso**, y nunca dos seguidos.

## Dónde no va nunca el humor

Errores, avisos sobre cualquier cosa **irreversible** (un borrado, una eliminación, una sobrescritura), **licencias**, **Secure Boot**, **drivers**, **seguridad** y **permisos**. Eso se escribe llano y completo. Un
texto *cerca* de una de esas cosas puede ser ligero; el mensaje en sí, nunca. El test lo comprueba: ningún texto serio puede contener un chiste del catálogo.

## Cómo se escribe un chiste

1. **Primero el dato, después el chiste.** «Tarda unos minutos y no está colgado: está pensando en sus cosas.» Nunca al revés.
2. **Nunca a costa de la persona**: ni de su equipo, ni de su experiencia, ni de sus decisiones. Una máquina que se queda corta recibe la verdad llana de qué no cabe y por qué.
3. **Sin doble sentido** y nada que pueda molestar. Los guiños de la cultura popular valen (los Caballeros que dicen NI quieren un arbusto); un chiste que necesita una segunda lectura, no.
4. **Corto.** Si hay que explicarlo, es demasiado largo.
5. **Las esperas se avisan**: un paso que puede tardar minutos dice que tarda, que no está colgado, y enseña el avance.
6. **La salida para máquinas no se toca**: JSON, campos de la API, códigos de salida, `--status` y todo lo que lee un programa no llevan humor.

## Cómo pasa un chiste al inglés

Cada texto con humor existe en español **y** en inglés. El chiste se **escribe** para cada idioma, no se traduce palabra por palabra. Si uno solo funciona en español, en inglés se cambia o se explica en pocas
palabras (*«cachondos in Spanish, which sounds better there»*). La prueba: ¿una persona que no habla español sonreiría, o al menos lo entendería?

## Para quien revisa

- [ ] La primera frase del texto da el dato.
- [ ] Un chiste como mucho, y ninguno en una zona seria.
- [ ] Existen el español y el inglés, y el inglés se sostiene solo.
- [ ] Nada a costa de la persona, nada con doble sentido.
- [ ] Un texto nuevo con humor se añade a [tone-catalogue.json](tone-catalogue.json).

Mira también los [agradecimientos](THANKS.es.md): son el corazón de este tono.
