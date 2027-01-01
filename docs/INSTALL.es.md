# Instalación de Veritmo: guía del instalador

[← Volver al README](../README.md) · [English version](INSTALL.md)

Esta guía cuenta cómo instalar Veritmo con **`veritmo setup`**, el asistente que se abre en tu navegador: qué te pregunta, qué hace y cómo se gestiona, prueba y desinstala después. No es una traducción de [INSTALL.md](INSTALL.md), que además tiene la referencia técnica de cada programa (`sd`, Piper, Whisper, Blender…), las tablas de memoria de vídeo y la instalación a mano en Linux; esa parte se queda en inglés. Si algo de aquí no coincide con lo que ves, manda lo que dice la pantalla y el inglés.

## La app de escritorio (Windows, macOS y Linux)

En un ordenador de escritorio lo más cómodo es la **app**: una ventana, sin terminal ni pestaña del navegador. En la [página de versiones](https://github.com/privadosIA/veritmo/releases) está el instalador de tu sistema (los hace `.github/workflows/release-desktop.yml`, junto a los archivos; todavía no están firmados):

| Sistema | Instalador | Desinstalar |
|---|---|---|
| Windows 10/11 | `Veritmo-<versión>-windows-x64-setup.exe` (por usuario, sin administrador; trae WebView2 si tu equipo no lo tiene) | *Configuración › Aplicaciones › Veritmo*. Si Veritmo está abierto pide cerrarlo (la app para en orden lo que arrancó y te pregunta antes si hay algo en marcha), y luego pregunta si borrar también tus datos |
| macOS (Apple Silicon) | `Veritmo-<versión>-macos-arm64.dmg`: arrastra la app a Aplicaciones (la primera vez, *Abrir igualmente* en *Ajustes del Sistema › Privacidad y seguridad*, porque no está firmada) | el menú de la app *Veritmo › Uninstall Veritmo…* (arrastrar la app a la papelera no ejecuta nada y deja la instalación), y al final ofrece moverse a la papelera |
| Linux (x86_64) | `veritmo_<versión>_amd64.deb`, o `Veritmo-<versión>-linux-x64.AppImage` | `sudo apt remove veritmo` quita lo que instaló cada usuario (sus datos se quedan); el AppImage tiene el *Uninstall Veritmo…* de la propia app |

Los instaladores llevan la app, el programa `veritmo`, el panel y `components.lock`, **no los motores**: la primera vez que se abre enseña la misma página que `veritmo setup` (te dice qué es tu equipo y no se descarga nada hasta que confirmes) y descarga lo que elijas de la release de componentes, comprobando cada SHA-256. Al terminar, *Abrir Veritmo* muestra el panel en esa misma ventana. Después la app se abre directamente en el panel; *Veritmo › Manage installation…* vuelve a la página que añade funciones, quita una o desinstala.

Cerrar la ventana termina todo lo que arrancó; si hay un render o una instalación en marcha, pregunta antes. Abrirla otra vez trae la ventana abierta al frente. Los enlaces a otros sitios se abren en tu navegador, y elegir una carpeta o guardar un informe usa los diálogos de tu sistema.

La app hace su propio icono y su entrada en la lista de aplicaciones, y **nunca** los de `veritmo setup` (`--for-app`); si la carpeta tiene una instalación hecha con el archivo, quita los iconos y la entrada que dejó, para que haya un Veritmo y no dos. El archivo sigue para servidores (Proxmox, Docker, SSH), para compilar tú los motores y para quien prefiera la terminal; el modo navegador es la misma página.

## Qué necesitas

- **Sistema**: Linux x86_64, Windows 10/11 x64 o macOS con Apple Silicon. En macOS con Intel no funciona.
- **Tarjeta**: una NVIDIA con controlador reciente para casi todo (imágenes, vídeo y música). En el Mac se usa la GPU de Apple (Metal). Sin tarjeta, o con una AMD o Intel, funciona lo que no renderiza y algunos motores con Vulkan o CPU, más lentos ([qué tarjetas](INSTALL.md#cards-that-are-not-nvidia)).
- **Memoria y disco**: 16 GB de RAM como mínimo razonable y 32 GB para todo. Cuenta unos 3 GB para los programas más los modelos que elijas: desde unos 4 GB con solo imágenes hasta 50 GB o más con los conjuntos grandes de vídeo y música.
- **Red** durante la instalación (GitHub y Hugging Face). Después, nada se descarga salvo los modelos que pidas.

Para saber qué puede hacer **tu** equipo antes de instalar nada: `veritmo machine`, o la primera pantalla del asistente, que te lo dice y **no instala nada hasta que confirmes**.

## Conseguir el programa

El repositorio guarda el código, no el programa. Si solo quieres usar Veritmo no necesitas Go, Node ni compilador: en la [página de releases](https://github.com/privadosIA/veritmo/releases) baja **el archivo de tu sistema**, descomprímelo y, desde esa carpeta, ejecuta `./veritmo setup` (`.\veritmo.exe setup` en PowerShell). Hay dos por sistema:

| Archivo | Qué es | Qué necesita |
|---|---|---|
| `veritmo-<versión>-windows-x64.zip`, `…-macos-arm64.tar.gz`, `…-linux-x64.tar.gz` | El normal: el programa, el dashboard y **los motores ya compilados** (carpeta `components/`). El asistente instala de ahí los que elijas, sin descargar programas. | Nada. |
| el mismo con `-build` antes de la extensión | Para **compilar los motores tú**: el programa, el dashboard y los scripts que los compilan, sin motores. | Un compilador y alguna cosa más (abajo). |

Cada archivo trae su `.sha256` (y la release un `SHA256SUMS`) para comprobar la descarga. Los archivos de Linux y macOS escriben a root como dueño de cada fichero (uid y gid 0, sin nombre): para descomprimir uno a mano, y sobre todo como root, usa `tar -xzf <archivo> --no-same-owner`, y los ficheros serán tuyos y no de un número de otra máquina. Lo que instala el asistente también se comprueba: el manifiesto del archivo es el que nombra `components.lock` (se verifica su SHA-256) y cada motor se compara con el SHA-256 y el tamaño del manifiesto antes de descomprimirse; el que no coincide no se instala. Los programas de otros proyectos (ffmpeg, Piper, Chrome for Testing…) se bajan de su propio proyecto, también con el SHA-256 comprobado.

El programa todavía no está firmado: la primera vez, Windows SmartScreen y macOS Gatekeeper avisan. En Windows: *Más información* y *Ejecutar de todas formas*. En macOS 15 o posterior: ábrelo una vez y luego *Ajustes del Sistema › Privacidad y seguridad › Abrir igualmente*, o `xattr -dr com.apple.quarantine <carpeta>` si llegó por red. El clic derecho › *Abrir* ya no funciona desde macOS 15.

### En un Mac, en una línea

Con Apple Silicon y macOS 14 o posterior, en Terminal:

```bash
curl -fsSL https://raw.githubusercontent.com/privadosIA/veritmo/main/scripts/install-macos.sh | sh
```

[El guion](../scripts/install-macos.sh) toma la última release, comprueba su SHA-256, la descomprime en `~/veritmo-program` y abre `veritmo setup`. El programa, sus iconos y su servicio se ejecutan desde esa carpeta, así que se queda; lo que creas y los modelos van en la carpeta donde instala el asistente (`~/Veritmo`). Volver a ejecutarlo actualiza, y la versión que había queda en `~/veritmo-program.previous`. `VERITMO_DIR` elige otra carpeta y `VERITMO_VERSION` otra release; lo que siga a `sh -s --` va a `veritmo setup`. HeartMuLa, DiffRhythm2, el clasificador de sonidos y el 3D piden macOS 15. Para quitarlo todo, desinstala desde el asistente y borra después las dos carpetas del programa.

**Sin archivo para tu sistema**, o para una versión de desarrollo, el programa se construye con Go: `go build -o veritmo ./cmd/veritmo` (`veritmo.exe` en Windows), más un `web/dashboard-full/` a su lado si quieres el dashboard ([web/README.md](../web/README.md)).

## `veritmo setup`, pantalla a pantalla

Ejecútalo y se abre una página en tu navegador. Con `--no-browser` imprime la dirección en vez de abrirla (útil por SSH, con un túnel); `--lang es|en` fija el idioma y `--dir <carpeta>` la carpeta de instalación. El idioma también se cambia en la propia página.

1. **Tu equipo.** La página empieza diciendo qué es tu máquina: su nivel, qué funciona y qué no, la memoria, la tarjeta, el controlador y el disco libre. No instala nada todavía.
2. **Nativa o Docker.** *Instalación nativa* pone los programas en tu equipo; *Todo en contenedores con Docker Compose* usa el stack de Docker (ver [Docker](#con-docker)). En Mac, Docker no puede usar la GPU de Apple y la página lo avisa.
3. **Programas ya compilados o compilarlos tú.** Con *Programas ya compilados* se instalan los motores del archivo. Con *Compilarlos yo* no se descarga ningún programa: la página te enseña *Lo que necesitas tener para compilar* (con la descarga oficial de cada cosa, lo que ya tienes marcado y un botón *Comprobar otra vez* para pulsar según lo instalas) y los *Comandos para compilar* ya adaptados a tu máquina: el `BACKEND` de tu tarjeta y, en Windows, que se ejecutan en **Git Bash** y no en PowerShell. La lista de herramientas por sistema está en [COMPONENTS.md](COMPONENTS.md#build-it-yourself).
4. **Dónde van los motores** (opcional). Por defecto *Automático*: los de la primera tarjeta con backend propio (CUDA en NVIDIA, Vulkan en AMD e Intel, Metal en Apple), o la CPU si no hay tarjeta. Puedes elegir otra tarjeta, Vulkan en una que no sea de Apple (experimental), o solo CPU. La página dice cuánto pesan los programas de cada opción. Una vez instalados los motores la elección **no se puede cambiar**: habría que quitarlos y volver a añadirlos. Se guarda en la instalación y la usan `veritmo machine` y `GET /api/machine`.
5. **Qué instalar.** (MiniMax H3 tiene una licencia que no cubre el uso en la Unión Europea, el Reino Unido, Corea del Sur ni Estados Unidos —quien esté ahí puede pedírsela a MiniMax [aquí](https://platform.minimax.io/h3-license)—: solo se instala si aceptas esa licencia, escribiendo `minimax-h3-community` en la página o con `--accept-licence minimax-h3-community`, y nada lo elige por ti; [detalles](MODEL_LICENCES.md#minimax-h3-and-its-anime2realism-lora).)  La página elige al principio solo *Lo esencial*: imágenes con Stable Diffusion 1.5, el vídeo pequeño AnimateDiff, la música con ACE-Step y la letra con Whisper, lo que corra en tu equipo. Todo lo demás es opcional, en grupos cerrados, con su peso, cuánto tarda a dos velocidades y las licencias con condiciones. Dos botones: *Solo lo esencial* y *Todo lo que mi máquina soporta*. Descargar todos los modelos lleva horas; lo que dejes puedes añadirlo después. Debajo se listan **todos los programas y bibliotecas** que se bajarán, con su peso, de dónde vienen y el principio de su SHA-256.
6. **Modelos que ya tienes en este equipo (opcional).** Pon una carpeta tuya con los ficheros por el nombre del catálogo: lo que coincide con el plan por nombre, tamaño y SHA-256 no se descarga, se enlaza (sin gastar espacio si es el mismo disco) o se copia, y la página dice cuánto ahorra. La carpeta solo se lee; una casilla permite guardar ahí también lo que se descargue, y un fichero tuyo no se sustituye nunca. Todos los modelos del catálogo llevan su SHA-256, y un fichero que no coincida no se toma: ese modelo se descarga. Desde la terminal sigue siendo `--models-dir`.
7. **Dónde instalar.** Muestra los discos con su espacio libre, una caja para la carpeta y, si tu sistema tiene diálogo, *Elegir carpeta…*. La carpeta se comprueba mientras escribes, sin escribir nada: si no cabe (y cuánto falta), si no puedes escribir, si es tu carpeta personal o de uso diario (Documentos, Escritorio…), de sistema, sincronizada con la nube o ya con cosas. En una carpeta con cosas, Veritmo se instala en una subcarpeta `Veritmo`. Lo que había antes sigue siendo tuyo: se apunta al instalar y desinstalar nunca lo ofrece para borrar; un enlace (un `media` que apunta a otro disco) se desenlaza, nunca se vacía.
8. **Instalar.** Cada elemento dice qué hace en cada momento (descargando, con cuánto y a qué velocidad; copiando y comprobando; verificando el SHA-256; descomprimiendo; reintentando tras un corte) y su barra no vuelve a cero al acabar la descarga. Hay una barra de toda la instalación y una línea *Ahora:*. Un modelo con varios ficheros se despliega con cada fichero, su tamaño y su progreso. Las descargas se comprueban y se reanudan. Al acabar se abre `dashboard-full`.

**Salir de la página.** Todas las pantallas tienen **Salir** arriba: termina `veritmo setup` (la terminal recupera su prompt, y la ventana de consola que Windows abrió para él se va con él) y la página dice que puedes cerrar la pestaña. Cerrar la pestaña también lo termina, a ese minuto, salvo que haya una instalación o las pruebas en marcha; con `--no-browser` y sin página abierta espera cinco minutos. Mientras una instalación corre, Salir pregunta antes (mira abajo).

**Cancelar.** *Cancelar instalación* está en la pantalla de instalar, y las demás pantallas muestran un aviso mientras una corre. Abre un diálogo con dos formas de parar: **Parar y conservar lo descargado** (la siguiente instalación sigue desde ahí) o **Parar y quitar lo que ha añadido esta instalación** (solo se va lo que puso esta vez: lo de una instalación anterior y tus datos se quedan). En los dos casos el asistente termina. Desde la terminal, `veritmo setup --cancel` para la instalación y deja la página abierta. Una página abierta mientras se instala (otra pestaña, una recarga) se abre en ella. Desde la terminal: `veritmo setup --status` lista las que corren y `veritmo setup --cancel` las para. En cada carpeta solo corre una a la vez.

**Abrir Veritmo.** Al final, *Abrir Veritmo* abre Veritmo y el asistente **termina su propio proceso** (el servidor sigue por su cuenta), salvo que se estén ejecutando las pruebas. Para gestionar, probar o desinstalar, vuelve a ejecutar `veritmo setup`.

## Dónde guardar los modelos y lo que generas

`/setup/` (y `veritmo setup --unattended`) tiene una sola sección, *Dónde guardar*: la carpeta de los modelos y la de lo que Veritmo genera, con el espacio libre de cada disco y las mismas comprobaciones del panel (ruta absoluta, ni la raíz ni una carpeta del sistema, escribible, con sitio; una carpeta de red apagada no se toma por vacía). Ahí está también *Modelos que ya tengo*: usar esa carpeta tal cual (`--share-models`) o copiar desde ella. `--media-dir DIR` fija los proyectos; `--accept-folder-warning CODIGO` acepta un aviso. Lo que eliges pasa a ser la elección de la instalación (junto a la base de datos): gana a las banderas, a `/etc/veritmo/env` y al script de Proxmox, que aún pueden dar el primer valor (`service install --models-dir/--media-dir` la escribe). Para cambiarla después: la tarjeta de Ajustes o `veritmo folders` ([CLI](CLI.es.md#dónde-se-guardan-los-modelos-y-lo-que-generas)). En un contenedor solo cuentan las carpetas que ve: la comprobación da la línea `pct set N -mpX …` o el volumen de compose que hace visible una.

## En un servidor sin pantalla

La página no es imprescindible. `veritmo setup --unattended` instala el paquete esencial (con `--server-only` deja fuera el panel de control y termina en la dirección de la API, `/api/openapi.json` y la página de gestión; o `--features all`, o los ids que listes, con `--backend` y `--dir`), se niega antes de descargar nada si no cabe o si no aceptaste una licencia (`--accept-licence stability-community`), imprime el nivel y lo que instaló, y sale con 0 si terminó, 1 si se detuvo (vuelve a ejecutarlo y sigue desde ahí) y 2 si no se puede hacer como se pidió.

`veritmo service install` arranca el servidor con la máquina, como servicio de systemd, con su dirección y su token en un fichero que solo lee el servicio (`--addr 0.0.0.0:4666 --generate-token` para una máquina a la que entras desde otra; fuera de loopback se niega a instalarse sin token, y el token generado se muestra una sola vez). `veritmo service status` dice cómo va y `veritmo service remove` lo quita.

**En Proxmox**, `scripts/proxmox/veritmo-lxc.sh` hace todo esto en un contenedor con un comando: [PROXMOX.es.md](PROXMOX.es.md).

**Bibliotecas del sistema en un Linux sin escritorio** (un servidor, un contenedor, la plantilla Ubuntu 24.04 de Proxmox). Los programas que baja `veritmo setup` las necesitan y una instalación mínima no las trae:

- **Chrome** («Gráficos animados (Chrome)»): `sudo apt install libnss3 libatk-bridge2.0-0 libcups2 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 libpango-1.0-0 libcairo2 libasound2t64 fonts-liberation fonts-noto-color-emoji`.
- **Blender** («Escenas 3D (Blender)»): `sudo apt install libsm6` (trae `libice6`). Sin ella Blender no arranca (`libSM.so.6: cannot open shared object file`). Medido en un Ubuntu 24.04 limpio, con los paquetes de `veritmo-lxc.sh` y una imagen renderizada con Cycles en el procesador: con `libsm6` renderiza; no hacen falta `libxi6`, `libxxf86vm1`, `libgl1` ni `libegl1`, que son de las ventanas. Con una tarjeta NVIDIA hacen falta además las bibliotecas del controlador dentro del contenedor, que `veritmo-lxc.sh` instala.

`veritmo-lxc.sh` y la imagen de ProxMenux ya las llevan. Chrome y Blender los busca el servidor en `bin/chrome-for-testing/` y `bin/blender/` de la carpeta de la instalación aunque no estén en el `PATH`; GSAP y las bibliotecas de los bloques de gráficos (`third_party/`) también llegan con «Gráficos animados (Chrome)», cada uno desde su origen, con versión y SHA-256 fijos.

**Instalación ligera, lo pesado fuera.** Los modelos son casi todo el peso, y lo que Veritmo genera (vídeos, música, imágenes) crece con el uso: en una máquina con poco disco, o en un contenedor, guarda las dos cosas en carpetas que no sean las de la instalación. `--share-models CARPETA` hace que `models/` de la instalación sea un enlace a `CARPETA` antes de descargar nada (el espacio de los modelos se mide allí, y en la carpeta de instalación solo el de los programas), así que no se copia nada y varias instalaciones pueden usar los mismos modelos; desinstalar los deja donde están, porque otras pueden necesitarlos. `veritmo service install --media-dir CARPETA` guarda los proyectos (lo que se genera) en `CARPETA`. Las dos carpetas tienen que existir y poder escribirlas el usuario que ejecuta Veritmo: son montajes que preparas tú, y Veritmo nunca los crea.

**La página sigue disponible**: `veritmo serve` también la sirve en `http://<máquina>:4666/setup/`, con el mismo token de acceso (ábrela como `/setup/?t=<token>`), de modo que una instalación hecha así se gestiona desde otro ordenador: añadir funciones, ver el nivel, pasar las pruebas de rendimiento. `veritmo serve` imprime esa dirección lista para abrir (con el token, y con la dirección de la máquina en la red cuando escucha en todas las interfaces, o el primer `--allowed-host`). Quitar la instalación que sirve la página apaga el servidor: la página lo avisa antes de confirmar, espera al ayudante que la quita y muestra *Hecho* cuando acaba (quitar solo modelos no lo apaga). Salir en esta página cierra la pestaña; el servidor sigue.

## El icono

Una instalación nativa deja un **icono de Veritmo**: `Veritmo.app` en macOS (escritorio y `~/Applications`), un acceso directo en Windows (escritorio y menú Inicio) y un `veritmo.desktop` en Linux (escritorio y menú de aplicaciones). Un clic abre Veritmo en el navegador, arrancando antes el servidor si no corre; debajo es `veritmo open --dir <carpeta>`. Si instalaste antes de que existiera, la pantalla de gestión lo hace con *Abrir Veritmo* o *Poner el icono*. Se hace sin permisos de administrador y **desinstalar lo quita**; uno que sustituiste por un fichero tuyo se queda.

## Gestionar lo instalado

Si vuelves a ejecutar `veritmo setup` sobre una carpeta que ya tiene una instalación, se abre la **pantalla de gestión** en vez del asistente:

- **Todas las instalaciones del equipo**: el asistente recuerda las carpetas donde instalaste y las lista con su tamaño y un botón *Gestionar*, de modo que una segunda instalación en otra carpeta se ve y se quita por separado. Una página abierta sobre una carpeta vacía se abre en la instalación que existe.
- **Añadir funciones**: lo que no instalaste, marcada cada una como *ya instalada* o *nueva para tu equipo*. Hay un botón para *Volver a lo instalado* desde ahí.
- **Cuando tu equipo cambia**: mira [Cuando tu equipo cambia](#cuando-tu-equipo-cambia), más abajo.
- **Quitar** un elemento, o *Desinstalar todo…*.

### Cuando tu equipo cambia

**No hace falta instalar otra vez.** Tus modelos y tus proyectos se quedan como están. Lo que puede cambiar es qué programas usa Veritmo. Busca tu caso:

1. **Otra tarjeta NVIDIA, en un equipo que ya tenía una.** Veritmo la ve sola la próxima vez que arranca, siempre que el driver de NVIDIA conozca la tarjeta (`nvidia-smi` la lista). Cada trabajo va a la tarjeta con más memoria libre, y un proyecto con varios vídeos los reparte entre las tarjetas. Reinicia Veritmo, o el ordenador. Leído en el código; las pruebas con dos tarjetas se hicieron en una máquina con dos, pero conectar una en un equipo que ya tenía Veritmo instalado no se ha probado.
2. **La primera tarjeta en un equipo que iba con la CPU, o una tarjeta de otra marca.** Veritmo ve la tarjeta, pero no cambia los programas que ya tienes: son los de CPU. Haz esto:
   - Abre la página de la instalación (`veritmo setup --dir <la carpeta de la instalación>`, o `http://<dirección>:4666/setup/` en un servidor en marcha). Bajo *Ahora te cabe, y antes no* lista las funciones que ahora caben y no están instaladas. Márcalas e instálalas.
   - Los motores que ya estaban instalados (`sd`, el de música) conservan su versión de CPU, y la página muestra el dispositivo bloqueado. Pulsa *Quitar* junto a cada uno y vuelve a añadir las funciones: entonces la página elige la versión de la tarjeta. Si habías elegido *Solo la CPU*, elige *Automático* cuando lo pregunte.
   - Una tarjeta de otra marca en Linux (AMD, Intel) no está soportada ni probada: mira [Tarjetas que no son NVIDIA](INSTALL.md#cards-that-are-not-nvidia).
   - Leído en el código; no probado en un equipo real.
3. **Proxmox.** El contenedor solo ve las tarjetas que se le pasan. En el host: `bash veritmo-lxc.sh --update-gpu --id N --gpu all` le da todas las que puede tener, y lo reinicia. Si la tarjeta es de una máquina virtual, usa `--share-gpu-with-vm VMID`. Los detalles están en [Proxmox](PROXMOX.es.md#las-tarjetas-gráficas). El guion se probó en un Proxmox simulado; la tarjeta por turnos, en uno real.
4. **Docker.** En `compose.yaml` el servidor pide todas las tarjetas NVIDIA (`count: all`): no hay nada que cambiar para él. Los contenedores de música (HeartMuLa, DiffRhythm2) y el de 3D cogen **una** tarjeta cada uno, por su número (`HEARTMULA_GPU`, `DIFFRHYTHM2_GPU`, `MODEL3D_GPU` en `.env`, 0 por defecto). Con dos tarjetas puedes dar una a cada uno. Los números son los de `nvidia-smi`, y una tarjeta nueva puede cambiarlos. Vuelve a crear los contenedores para que vean la tarjeta nueva: `docker compose up -d --force-recreate`. Solo NVIDIA, con el NVIDIA container toolkit. No probado: cambiar de tarjeta con la pila montada.
5. **Se quita una tarjeta**, sobre todo la que elegiste al instalar.
   - Si tenías dos, Veritmo sigue con la otra. No haces nada.
   - Si era la única, Veritmo arranca como un equipo sin tarjeta, y lo dice en el entorno. Los programas hechos para esa tarjeta (los CUDA, y los servicios de música de PyTorch, que no tienen camino por CPU) la necesitan y no funcionarán sin ella. Vuelve a poner la tarjeta, o abre la página de la instalación, quita esos programas y añádelos otra vez: elige las versiones de CPU.
   - Si habías elegido *Solo la CPU*, no cambia nada. Si habías elegido *Vulkan en esa tarjeta*, es igual que lo anterior.
   - Proxmox: `bash veritmo-lxc.sh --update-gpu --id N` saca del contenedor las tarjetas que ya no están, y lo dice. El contenedor arranca aunque falte un dispositivo.
   - Docker: un contenedor atado a un número que ya no existe puede no arrancar. Cambia `HEARTMULA_GPU` (y los demás) por un número que exista.
   - Leído en el código; lo que muestran los programas CUDA sin su tarjeta no se ha probado.
6. **Dos tarjetas trabajando a la vez** necesitan unos 20 GB de RAM libres. Con menos, los vídeos van de uno en uno. La cifra exacta depende del modelo de vídeo: la ejecución dice en su aviso cuánta RAM haría falta. En un contenedor de Proxmox: `pct set N --memory 20480`.
7. **La lista *Ahora te cabe, y antes no*** está en la pantalla de gestión. La instalación guarda lo que valía cada función en tu máquina en ese momento (sí, justo, no…). Cada vez que se abre la pantalla evalúa de nuevo la máquina y lista lo que ahora cabe, no estaba disponible entonces y no está instalado. La pantalla de añadir funciones marca cada una como *ya instalada* o *nueva para tu equipo*. Una instalación hecha antes de que esto se guardara no tiene con qué comparar y no lista nada.

## Tarjetas de 8 GB o menos

Con 8 GB de memoria de vídeo (la tarjeta medida es una RTX 5060) el asistente te da lo que cabe:

- Para la música, dos paquetes de ACE-Step para tarjetas de 8 y 6 GB (`music-acestep-8gb`, `music-acestep-6gb`: el modelo turbo en Q4_K_M y el modelo de lenguaje de 4B o 0,6B, fijados con su SHA-256). Un proyecto de música que no nombra sus modelos usa el paquete que cabe en la tarjeta en la que corre; con dos tarjetas cuenta la menor.
- Un **modo de poca memoria de vídeo** para las imágenes con Stable Diffusion 1.5 (`--offload-to-cpu --clip-on-cpu --vae-tiling`): unos 2,9 GB de memoria de vídeo en vez de 4,7 GB, con el mismo tiempo en la prueba. El pipeline lo usa solo en tarjetas de 8 GB, que es donde se midió; las demás van como siempre.
- En la tabla de capacidades, los veredictos `yes-slow` y `tight-slow` para lo que solo cabe con parte del modelo en RAM. Una tarjeta que no puede con el ACE-Step completo recibe el paquete de 8 o 6 GB como esencial, en vez de un simple *no cabe*.
- Si tu tarjeta es **anterior** a las que traen los motores CUDA ya compilados (las GTX 10 y 9, Titan V; los motores cubren de la serie RTX 20 a la 50), el asistente lo dice antes de instalar nada y ofrece dos salidas: Vulkan o compilarlos tú.

Las cifras de qué cabe en cada tarjeta están en [la tabla de INSTALL.md](INSTALL.md#what-runs-with-how-much-video-memory).

## Pruebas de rendimiento (opcional)

Con Veritmo instalado, la pantalla *Pruebas* ofrece unas pruebas pequeñas con lo que tiene la instalación: una imagen de 512×512 con Stable Diffusion 1.5 (o XL), la misma imagen con poca memoria de vídeo (opcional, para tarjetas de 8 GB o menos), un clip de motion graphics de 4 segundos y una canción instrumental de 10 segundos con ACE-Step, con el motor que elijas y con *Ejecutar todas* o cada prueba por separado, que también se puede cancelar.

Cada resultado dice el tiempo, el motor y el backend, la memoria (RAM y la memoria de vídeo que necesitó la prueba, leída con `nvidia-smi`) y guarda lo que hizo para que lo veas. El informe se guarda en `reports/` de la carpeta de instalación y puedes descargarlo (*Exportar el informe*) o copiarlo con todos los resultados. **No se envía nada a ningún sitio** y el informe no lleva rutas, usuario ni nombre de máquina. Si quieres que tu equipo entre en la comparación, adjunta ese fichero a una incidencia del proyecto (es JSON plano: léelo antes); quien mantiene el repositorio lo añade a `benchmarks/`. Los informes de máquinas reales y su tabla están en [DEVELOPMENT.md](DEVELOPMENT.md#the-benchmark-of-veritmo-setup-small-on-the-install-that-is-there).

Dos informes solo son comparables si usaron el mismo modelo (el informe dice cuál).

## Con Docker

En la pantalla de modo, *Todo en contenedores con Docker Compose* hace la instalación con el stack de `compose.yaml` en vez de en tu sistema: el servidor, su MySQL y lo que lo acompaña arrancan desde un fichero, y los programas se compilan **dentro de una imagen** y se escriben en carpetas de tu equipo. Necesita Docker con Compose v2 y, para la GPU, el NVIDIA Container Toolkit (no necesita Go, CMake, CUDA ni Node en el equipo).

- El archivo de la release trae `compose.yaml`, `.env.example` y `deploy/compose/mysql/users.sh`, y el asistente los copia a la carpeta de instalación. Si ya había uno, lo sustituye por el de la release (el fichero va con su versión), salvo tu `.env`, que nunca se toca, y un `.env.example` que ya esté ahí, que se respeta. Si el archivo no los trae y la carpeta tampoco, para con un mensaje que lo dice, en vez de un error de fichero que falta más adelante.
- Las imágenes `veritmo-server` y `veritmo-tools` se descargan del GitHub Container Registry ([IMAGES.md](IMAGES.md)), así que el equipo debe llegar a él; el archivo no lleva el `Dockerfile`.
- Si Docker no responde, la página lo dice (*Docker no responde*: arráncalo si lo tienes). En Mac el modo Docker se avisa y no se recomienda.
- **Aún no se ha probado de punta a punta en una máquina real desde el archivo**; las piezas sí (la imagen del servidor arranca, migra su base y responde en `/api/health`).

A mano, sin el asistente, son estos pasos (más detalle en [COMPOSE.md](COMPOSE.md) y en [INSTALL.md](INSTALL.md#with-docker-compose)):

```bash
bash scripts/compose-init.sh                              # comprueba Docker y el runtime de NVIDIA, y crea .env con secretos generados y las carpetas
docker compose --profile install run --rm installer check # qué hay instalado y qué falta; no cambia nada
docker compose --profile install run --rm installer       # instala lo que falta (la primera vez compila sd con CUDA: tarda)
docker compose up -d                                      # el servidor y sus piezas
```

## Actualizar

Después de cada actualización ejecuta `veritmo data migrate` antes de arrancar el servidor. Una versión que añade una tabla o una columna no arranca hasta que se ejecuta, y si no hay nada que migrar no hace nada. Con Docker Compose lo hace el servicio `migrate` (ver [COMPOSE.md](COMPOSE.md)).

## Desinstalar

- **Desde el asistente**: en la pantalla de gestión, *Quitar* para un elemento y *Desinstalar todo…* para todo. Antes de quitar nada, la página enseña qué se iría, qué libera y qué se queda, y no hace nada hasta que confirmes. Tus datos (proyectos, biblioteca) no se tocan salvo que quites todo, lo marques y escribas la palabra que te pide. Al desinstalar todo, la instalación se olvida: recargar la página muestra el asistente, no una instalación que ya no está.
- **Desde el sistema**: en **Windows**, Veritmo aparece en *Configuración > Aplicaciones* (una entrada de tu usuario, sin administrador) y su botón *Desinstalar* ejecuta `veritmo setup --uninstall --dir <carpeta>`, que abre la página en lo que se quitaría (sin dejar una ventana de consola abierta). Si borras la carpeta desde la que lo descomprimiste, el botón deja de funcionar (ejecuta `veritmo setup` desde otra copia). En **Linux**, el icono del menú tiene la acción *Uninstall Veritmo* con el botón derecho. En **macOS** el sistema no tiene un botón así, y arrastrar `Veritmo.app` a la papelera quita solo la app: el asistente deja por eso *Desinstalar Veritmo.app* en Aplicaciones, que abre la misma pantalla. Al desinstalar todo se van también los iconos, incluidos los de una versión anterior que la instalación ya no lista (los nombres conocidos en los sitios conocidos que abren esta carpeta); uno que hayas cambiado, o que el sistema no suelte, se queda y la página lo lista.
- **Desde el dashboard**: el servidor tiene la API (`GET /api/install`, `POST /api/install/uninstall/plan` y `POST /api/install/uninstall`; ver [http-api.md](http-api.md)) con tres modos: todo, solo los modelos (programas, bibliotecas y datos se quedan) o un conjunto elegido. Una desinstalación que toca programas para el servidor y la termina un ayudante; lo que hizo queda en `last-uninstall.json`.

## Qué se ha probado en cada sistema

Instalar, reanudar, elegir carpeta, el icono y desinstalar se probaron a mano en los tres sistemas el 7 de diciembre de 2026; la gestión de una instalación existente también. Los motores: Linux con NVIDIA (CUDA), Windows con NVIDIA (CUDA) y Mac con Apple Silicon (Metal). Lo que **falta por probar** en cada sistema, con su detalle, está en [INSTALL.md](INSTALL.md#veritmo-setup-on-each-system-what-has-been-run); en resumen, las pruebas de rendimiento en Windows, los modelos desde una carpeta local en Windows y Linux, y el modo Docker desde el archivo.

## Si algo falla

**Pedir ayuda: qué registro pegar.** Pega el final del registro del servidor, y nada más: `journalctl -u veritmo -n 200 --no-pager` si corre como servicio (con `--user` si es un servicio de tu cuenta), `veritmo.log` en la carpeta de instalación si lo lanzas con el icono o con `veritmo setup`, y `docker logs --tail 200 <contenedor>` con Docker. Del guion de Proxmox, `/var/log/veritmo-lxc.log`. **La clave de acceso no sale en ninguno**: el servidor escribe su dirección sin la clave salvo que su salida sea una terminal (un servicio, un contenedor y un archivo no lo son), y el guion no guarda ni la clave ni las contraseñas en su registro. Si usaste una versión anterior, esos registros pueden llevarla: cámbiala con `veritmo service token --new` (hace otra, reinicia el servicio y la enseña una vez) antes de pegar. No pegues nunca el archivo `/etc/veritmo/env`, un enlace que termine en `?t=…` ni la línea «Clave de acceso».

Los primeros sitios donde mirar son `veritmo.log`, en la carpeta de instalación, y el panel *Dónde está cada cosa* de la página. Para el resto, la sección [Troubleshooting](INSTALL.md#troubleshooting) de INSTALL.md y, si pruebas un sistema o una tarjeta poco habitual, cuéntanos qué funcionó y qué no (la salida de `veritmo machine` ayuda).

Todos los comandos de terminal (`veritmo setup`, `machine`, `open`…) están en [CLI.es.md](CLI.es.md).
