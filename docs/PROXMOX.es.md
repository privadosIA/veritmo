# Veritmo en un contenedor de Proxmox

[← Volver al README](../README.md) · [English version](PROXMOX.md)

Mucha gente que usa Proxmox prefiere un contenedor LXC a una máquina virtual o a Docker: arranca al instante, comparte la memoria y el disco del host, se copia y se
instantánea como cualquier otro invitado y, a diferencia de una VM con la tarjeta pasada entera, **varios contenedores pueden usar la misma tarjeta NVIDIA** (Veritmo,
Ollama, un servidor multimedia). `scripts/proxmox/veritmo-lxc.sh` crea uno, y está escrito para quien no sabe nada de tarjetas, drivers ni LVM: **mira tu máquina, te cuenta
lo que encontró, te propone y te pregunta antes de cambiar nada**.

Crea un contenedor **ligero**: el sistema, el programa y los motores, unos pocos GB. Lo pesado vive en **carpetas del host** que se montan dentro: los modelos (casi todo el
peso) y lo que genera Veritmo (vídeos, música, imágenes, que crece con el uso). No se copian al contenedor, sobreviven a él y varios contenedores pueden usar los mismos modelos.

## El comando

Ejecútalo en el host de Proxmox, como root, en una terminal. Léelo antes (es un script de shell que crea invitados y, si se lo permites, instala un driver):

```bash
curl -fsSLO https://raw.githubusercontent.com/privadosIA/veritmo/main/scripts/proxmox/veritmo-lxc.sh
bash veritmo-lxc.sh --dry-run        # mira la máquina e imprime todo lo que haría; no hace nada de ello
bash veritmo-lxc.sh                  # lo mismo, guiado: pregunta y solo actúa cuando dices que sí
```

Habla español o inglés según el sistema (`--lang es|en` para elegir). En una terminal te enseña lo que encontró y pregunta lo poco que importa:

```
# las tarjetas NVIDIA de este equipo
  0000:02:00.0  GeForce RTX 4070 — es de la máquina virtual 100: no se toca
  0000:81:00.0  GeForce RTX 5060 Ti — libre: nadie la usa
# esto es lo que voy a hacer en el host
  - instalar el driver NVIDIA 580.126.09 en el host (módulos abiertos, DKMS), bloquear nouveau y dejar cargado el módulo al arrancar
  - crear el contenedor 101 (16 GB de disco, 4 núcleos, 8192 MB) y arrancarlo con el host
  - pasarle la tarjeta GeForce RTX 5060 Ti (solo esa)
  ...
¿Sigo? [s/N]
```

No se cambia nada antes de esa pregunta. **Sin terminal y sin `--yes` se niega a cambiar nada**, así que un script no puede darte una sorpresa. `--yes` acepta los valores por
defecto, pero los dos cambios más pesados hay que pedirlos por su nombre: `--install-host-driver` y `--make-share-volume`.

Al terminar imprime la dirección de Veritmo, el **token de acceso** (solo se muestra entonces; queda en `/etc/veritmo/env` dentro del contenedor), la dirección de la página que
gestiona la instalación y **cómo deshacer cada cosa que hizo**:

```
Veritmo está funcionando en el contenedor 101.
  Dirección:   http://192.168.1.77:4666/
  Gestionarlo: http://192.168.1.77:4666/setup/?t=<el token>
```

Necesita una release publicada de Veritmo que tenga el archivo de Linux (`veritmo-<versión>-linux-x64.tar.gz` con su `.sha256`; `--release vX.Y.Z` elige una) o la dirección de uno
que guardes tú (`--archive-url`, para un espejo o una bifurcación). El archivo se comprueba contra su SHA-256 antes de descomprimirse.

## Qué cambia y qué no cambia en tu host

| Siempre | Solo si dices que sí |
|---|---|
| Crea un contenedor y añade las líneas de su tarjeta y de sus montajes al fichero de ese contenedor en `/etc/pve/lxc/` | Instala el driver de NVIDIA en el host (y bloquea `nouveau`) |
| Escribe un registro de todo lo que hizo (`/var/log/veritmo-lxc.log`) | Crea un volumen LVM-thin para los modelos y lo generado, lo formatea y lo añade a `/etc/fstab` |
| Copia cada fichero que edita antes de editarlo (`<fichero>.veritmo-bak-<fecha>`) | Cambia el propietario de una carpeta compartida (`--fix-permissions`: solo la carpeta, nunca lo de dentro) |

**Nunca** toca una tarjeta que sea de una máquina virtual, nunca cambia un contenedor o una VM que ya existan, nunca borra nada, y nunca crea una carpeta compartida que tú hayas
nombrado (son montajes que preparas tú: los comprueba y dice si no pueden funcionar).

## La tarjeta NVIDIA

Lista las tarjetas NVIDIA y dice de quién es cada una: *libre*, *la usa el driver del host*, *reservada para pasarla (vfio)* o *es de la máquina virtual N*. Una tarjeta de una máquina
virtual no se le da nunca al contenedor; con dos tarjetas, una puede quedarse en la VM y la otra ir al contenedor, y el script encuentra la libre.

Si la tarjeta libre no tiene driver en el host, ofrece instalar uno. Es lo más invasivo que hace, así que te cuenta qué implica (un módulo del kernel compilado en tu host, unos minutos) y
espera un sí. Antes de instalar nada comprueba, en este orden:

- **Secure Boot.** Si está activo, el kernel solo carga módulos firmados y el que se compila no lo está, así que no funcionaría: lo dice y se detiene sin haber cambiado nada (o sigue
  sin tarjeta, si no la habías pedido).
- **Que el driver soporte tu tarjeta.** Un driver puede compilar e instalarse perfectamente y aun así rechazar la tarjeta al arrancar. El script lee la lista de tarjetas soportadas de
  NVIDIA para cada versión candidata, busca el identificador PCI de la tuya (una RTX 5060 Ti es `10de:2d04`) y no instala nada si ninguna la soporta.
- **Que la versión compile con tu kernel.** Parte de la rama más antigua que lo hace (la 580 para el kernel 6.17 y todos los 7.x), para que un kernel nuevo de Proxmox no reciba un driver
  que no puede compilar. `--nvidia-driver VER` elige otra.
- **Que las fuentes de paquetes del sistema sean coherentes**, si tiene que instalar herramientas de compilación: unas fuentes que nombran otro Debian que el que usas mezclarían dos
  versiones, y se detiene antes.

El driver es el instalador de NVIDIA, **con los módulos abiertos del kernel** (los únicos que soportan las tarjetas Blackwell, como la serie RTX 50) y DKMS, de modo que se recompila solo al
cambiar el kernel. El módulo se carga enseguida: sin reiniciar, y una tarjeta que tenga una máquina virtual no se ve afectada (el driver deja en paz las tarjetas que vfio ya ha
reclamado, y el script pide al sistema que vfio vaya primero).

Después el contenedor recibe esa tarjeta **por su número de dispositivo**, no por el orden en que la lista `nvidia-smi` (no siempre coinciden), y **dentro del contenedor el userland de NVIDIA
exactamente de la misma versión**, sin módulo del kernel. Una versión distinta detiene CUDA con `Failed to initialize NVML: Driver/library version mismatch`, así que **después de actualizar el
driver del host**, lleva el contenedor a la misma versión:

```bash
bash veritmo-lxc.sh --update-gpu --id 101
```

La tarjeta se comparte, no se divide: su memoria es la misma para todos los contenedores que la usan, así que Veritmo, Ollama y el resto compiten por ella.

## Secure Boot

Si la tarjeta va a ir al contenedor, **Secure Boot tiene que estar desactivado, o hay que firmar el módulo del driver**. Es lo más probable que impida que una tarjeta funcione en Proxmox, así
que el script lo busca antes de tocar nada y, si lo encuentra, imprime estos pasos.

**Qué es.** Secure Boot es un ajuste del firmware de la **máquina física** (el menú BIOS/UEFI de la placa, al que se entra pulsando una tecla al encender). Con él activo, el kernel está
*bloqueado* y solo carga módulos firmados con una clave que conoce. El kernel de Proxmox está firmado, pero el módulo de NVIDIA se compila en tu host, así que no lo está, y el kernel lo
rechaza. **No** es la opción que Proxmox llama «BIOS» en cada máquina virtual (OVMF o SeaBIOS): esa es el firmware de la propia máquina virtual, con sus propias claves de Secure Boot
(`efidisk0 ... pre-enrolled-keys=1`), y nada de lo que hagas con el del host la cambia.

**Cómo saber si lo tienes.** Cualquiera de estos lo dice:

```bash
mokutil --sb-state                      # SecureBoot enabled / SecureBoot disabled
dmesg | grep -i "secure boot"           # «secureboot: Secure boot enabled» y «Kernel is locked down from EFI Secure Boot mode»
```

**A. Desactivarlo (lo más sencillo, y lo que hacen casi todas las guías de GPU en Proxmox).**

1. Reinicia el host y entra en la BIOS/UEFI (normalmente con `Supr` o `F2` al arrancar).
2. Busca *Secure Boot* (en *Security* o en *Boot*) y ponlo en *Disabled*. En algunas placas hay que cambiar antes su modo a *Custom*.
3. Guarda, arranca Proxmox de nuevo y comprueba `mokutil --sb-state`: debe decir `SecureBoot disabled`.
4. Vuelve a ejecutar el script.

Reiniciar apaga todas las máquinas virtuales y contenedores que estén en marcha. **El ajuste es de la máquina, no de un sistema operativo**: si tienes más de uno instalado, desactivarlo para uno lo
desactiva para todos. Si ya lo habías desactivado y vuelve a estar activo, algo lo puso otra vez: una actualización de la BIOS o un reinicio de sus ajustes (el valor de fábrica suele ser *activado*),
restaurar las claves de fábrica de Secure Boot, o una opción como *OS Type* / *Windows OS Configuration* en *Windows UEFI Mode* (en las placas MSI fuerza Secure Boot activado; *Other OS* lo desactiva).
Mira esas además del interruptor de Secure Boot, y comprueba `mokutil --sb-state` tras el siguiente reinicio. Lo que se pierde: la protección que dan Secure Boot y el bloqueo del kernel frente a código sin firmar al
arrancar. No cambia la configuración de tus máquinas virtuales.

**B. Mantener Secure Boot y firmar el módulo.** [Proxmox lo documenta](https://pve.proxmox.com/wiki/Secure_Boot_Setup) para los módulos DKMS. Hace falta:

1. Una clave de firma (una *MOK*, clave del propietario de la máquina): DKMS crea un par en `/var/lib/dkms/mok.key` y `mok.pub`.
2. Que el DKMS de NVIDIA firme con ella, cosa que [no hace por defecto](https://forums.developer.nvidia.com/t/unexpected-driver-behavior-secure-boot-blocks-drivers-or-primary-display-freezes/334350)
   (se nombra la clave en `/etc/dkms/framework.conf`, o se le da al instalador de NVIDIA), y hay que firmar todos los módulos que carga el driver.
3. Inscribir la clave pública en el firmware: `mokutil --import /var/lib/dkms/mok.pub`, que pide una contraseña de un solo uso.
4. Un reinicio **con la consola delante** (monitor y teclado, o IPMI/KVM): aparece unos segundos una pantalla azul (MokManager) y eliges *Enroll MOK*, *Continue*, *Yes* y escribes la
   contraseña. Si se acaba el tiempo la clave no queda inscrita y no se rompe nada, pero hay que empezar de nuevo desde el paso 3.

Lo que cuesta: la clave privada vive en el disco del host (cualquiera con root podría firmar un módulo, lo cual sigue siendo mejor que tener Secure Boot apagado); una actualización de la
BIOS o un reinicio de sus ajustes [puede borrar las claves inscritas](https://gist.github.com/lijikun/22be09ec9b178e745758a29c7a147cc9), y el driver deja de cargar hasta que inscribas de
nuevo (el host sigue arrancando); hay [informes de módulos firmados que aun así se rechazan](https://forums.almalinux.org/t/nvidia-smi-failed-unable-to-communicate-with-the-nvidia-driver-on-almalinux-10-1-rtx-4000-blackwell/7204)
en algunos sistemas; y el kernel sigue bloqueado. Tiene sentido cuando una política exige Secure Boot. **El script todavía no hace esto**, y no se ha probado con una tarjeta Blackwell en un
kernel 7.x.

**C. Seguir sin la tarjeta por ahora.** `bash veritmo-lxc.sh --gpu none` crea el contenedor en CPU: todo lo demás (las carpetas compartidas, el servicio, la página que lo gestiona) funciona
igual. Cuando Secure Boot esté desactivado, vuelve a ejecutar el script con `--install-host-driver` (crea otro contenedor: borra el primero con `pct destroy <id>`).

## Carpetas compartidas

`--share-models /tank/veritmo/models` hace que `models/` de la instalación sea un enlace a esa carpeta antes de descargar nada, así que los modelos se escriben allí y nunca se copian; el
espacio para ellos se mide allí y el de los programas en el contenedor. `--share-media /tank/veritmo/media` guarda allí los proyectos (lo que se genera). Las dos se montan con `backup=0`, de
modo que una copia de seguridad de Proxmox del contenedor no copia cientos de GB: haz copia de esas carpetas como haces con el resto de tu almacenamiento.

**Si no tienes carpetas**, en una terminal ofrece crear un volumen para ellas en tu pool LVM-thin: un tamaño (hasta 400 GB y nunca más del 70 % de lo libre), formateado como ext4,
montado en `/mnt/veritmo`, con una entrada en `fstab` que no detiene el arranque si falla. `--make-share-volume 400G` lo pide sin terminal. Un volumen thin solo ocupa lo que se escribe,
pero un pool que se llena tira abajo lo demás que hay en él: por eso el tamaño es un máximo y se programa `fstrim`, para devolver lo que borres. Sin pool, el contenedor guarda los modelos
dentro y necesita un `--disk` mayor.

**Quién puede escribir en una carpeta que nombres tú.** Es la parte que más suele fallar. En un contenedor **sin privilegios** (el de por defecto) el root del contenedor no es el root del host: es un
identificador de usuario alto, `100000` salvo que tu `/etc/subuid` diga otra cosa. Una carpeta del host que pertenece a otro usuario no se puede escribir desde dentro. El script la mira antes de
crear el contenedor, te lo dice con el comando exacto y no cambia nada:

```
chown 100000:100000 /tank/veritmo/models
```

`--fix-permissions` lo ejecuta por ti, **solo sobre la carpeta**, nunca sobre lo que hay dentro, y solo si no es un recurso de red. Otras tres salidas:

- **Un recurso de red (NFS, CIFS).** Quién puede escribir lo decide el servidor, no el host, así que un `chown` en el host no hace nada. Mapéalo en el servidor: en NFS, exporta con
  `all_squash,anonuid=100000,anongid=100000`. El script reconoce estas carpetas y lo dice.
- **`--privileged`.** El root del contenedor es el root del host: no hay propiedad que cambiar y hay menos aislamiento. Es la salida cuando los identificadores no se pueden hacer coincidir.
- **Una carpeta que escribe todo el mundo.** Funciona, y es lo menos cuidadoso.

**Varios contenedores pueden usar la misma carpeta de modelos.** Instálalos uno detrás de otro: dos instalaciones que descargan el mismo modelo a la vez no se coordinan. **Desinstalar uno nunca borra
los modelos compartidos** (la instalación anota que son compartidos y su plan de desinstalación dice que se quedan): otro contenedor puede necesitarlos. Para liberar el espacio, bórralos tú de la carpeta.

## Las ventanas, la contraseña y la red

En una terminal, si está `whiptail` (Proxmox lo trae), el script pregunta en ventanas de colores; sin él, o con `--plain`, las mismas preguntas en texto. No se cambia nada hasta que has visto
el plan completo en una ventana y has dicho que sí; cancelar cualquier ventana no cambia nada.

- **La contraseña de root** (dos veces, o vacía y el script genera una y te la dice una sola vez al final). Se pone con un fichero que solo root puede leer, nunca en una línea de
  comandos, y nunca en el registro. `--root-password-file FICHERO` (o `VERITMO_ROOT_PASSWORD`) la da sin preguntas.
- **SSH**, en una ventana propia: con un usuario con sudo y contraseña (recomendado), con una clave pública (más seguro: la pegas y va a root y al usuario), con root y contraseña (menos seguro; Ubuntu lo bloquea por defecto) o ninguno (solo la consola de Proxmox). `--ssh`, `--no-ssh`, `--ssh-key-file FICHERO` y `--ssh-root-password` para scripts. El cartel y el resumen muestran el comando `ssh` que hay que usar.
- **Un usuario con sudo**, si lo quieres (`--user NOMBRE`, `--user-password-file FICHERO`). Importa para SSH: root no puede entrar por SSH con contraseña (lo normal en Ubuntu); un usuario sí.
  Sin él, entras con `pct enter <id>` o con la consola de Proxmox.
- **El almacenamiento** del disco del contenedor, cuando el host tiene más de uno que admite contenedores (`--storage NOMBRE` para darlo): la ventana muestra cada uno con su espacio libre.
- **La dirección**: automática (DHCP) o fija con su puerta de enlace (`--ip`, `--gw`). El modo *personalizado* pregunta además el nombre, los núcleos, la memoria, el disco, el puente, el DNS y
  el aislamiento: *sin privilegios* (el root del contenedor no es el root del host, así que quien se escape del contenedor no manda en el servidor: recomendado) o *privilegiado*.
- **Arrancar con el host**: se pregunta en una ventana (`--no-onboot` para scripts). Es lo normal para un servicio; si enciendes la máquina para otras cosas (juegos, otras máquinas virtuales) di que no y lo arrancas tú con `pct start <id>`. Se puede cambiar después con `pct set <id> --onboot 0|1`.
- **La tarjeta**: una ventana lista las tarjetas libres y *Ninguna*; las que son de una máquina virtual se nombran y no se pueden elegir, aunque solo tengas una libre.
- **Dónde van los modelos y lo generado**, cada uno por separado: un volumen nuevo de este Proxmox, **una carpeta de este host** (un disco, un montaje, un NAS que ya tengas montado),
  **un NAS por NFS** o **una carpeta de red Samba/SMB** que el script monta por ti (`--mount-models nfs:SERVIDOR:/ruta` o `smb://SERVIDOR/recurso`, `--smb-credentials FICHERO`; una línea en
  `/etc/fstab`, con copia antes), o dentro del contenedor. En SMB los ficheros se dan al root del contenedor; en NFS decide el servidor quién puede escribir (mira las carpetas compartidas).

El primer enlace, **Veritmo (la aplicación)**, es `http://<ip>:4666/?t=<token>`: el propio servidor guarda el token en el navegador y te lleva a la aplicación ya conectada, sin la ventana de conexión (el token tiene 24 caracteres, así que el enlace es lo bastante corto para hacer clic). (Si escribes la dirección a secas `http://<ip>:4666/` en otro navegador, la aplicación pide el token: la dirección se deja en blanco.)

Al entrar en el contenedor (consola o SSH) un cartel muestra **las dos páginas**: `http://<ip>:4666/` (Veritmo) y `http://<ip>:4666/setup/?t=<token>` (instalación y gestión), si el
servicio está en marcha, la tarjeta, el sistema, el nombre y la IP. El script imprime lo mismo al final. Los textos de Ubuntu se apartan a `/etc/update-motd.d.disabled` (devuélvelos para recuperarlos). Para poner el cartel en un contenedor hecho antes: `bash veritmo-lxc.sh --update-banner --id <id>`.

## Las opciones

`bash veritmo-lxc.sh --help` las tiene todas. Las que la gente cambia:

| Opción | Qué | Por defecto |
|---|---|---|
| `--id`, `--hostname`, `--storage` | El contenedor y dónde está su disco | siguiente id libre, `veritmo`, el primer almacenamiento que admite contenedores |
| `--disk`, `--cores`, `--memory` | Tamaño | 16 GB, 4 núcleos, 8192 MB |
| `--bridge`, `--vlan`, `--ip`, `--gw`, `--dns` | Red | `vmbr0`, DHCP |
| `--gpu auto\|nvidia\|none`, `--gpu-device 0000:81:00.0` | La tarjeta | `auto`: una libre si la hay |
| `--install-host-driver`, `--nvidia-driver VER` | Permitir el driver en el host; elegir su versión | no permitido; una que soporte tu tarjeta y tu kernel |
| `--share-models`, `--share-media` | Carpetas del host | se ofrece un volumen, o dentro del contenedor |
| `--make-share-volume SIZE`, `--share-mount` | Crear el volumen | no se crea, montado en `/mnt/veritmo` |
| `--features` | Qué instalar: `essential`, `all` o ids | `essential` |
| `--release`, `--archive-url` | Qué Veritmo | la última release |
| `--privileged`, `--fix-permissions` | Ver las carpetas compartidas | sin privilegios, nada se cambia |
| `--root-password-file`, `--user`, `--user-password-file`, `--plain` | La contraseña de root, un usuario extra con sudo, texto en vez de ventanas | se pregunta en una ventana |
| `--mount-models`, `--mount-media`, `--smb-credentials` | Carpetas de red (NFS, SMB) montadas por ti | ninguna |
| `--yes`, `--dry-run`, `--lang` | Sin preguntas; solo imprimir; idioma | pregunta; lo hace; el del sistema |

**Cuánta memoria y disco.** El límite de memoria del contenedor es la RAM con la que trabaja Veritmo: `veritmo machine` dentro la informa y el servidor no añade un segundo límite propio. Dale lo
que necesiten los modelos que vayas a usar (mira [la tabla de qué corre con cuánta memoria](INSTALL.md#what-runs-with-how-much-video-memory)): un modelo se copia a la RAM además de a la tarjeta
mientras carga.

## Gestionarlo

La página que gestiona la instalación la sirve el propio Veritmo en `http://<dirección>:4666/setup/?t=<token>`: qué está instalado y cuánto ocupa, el nivel de la máquina, añadir funciones, las
pruebas de velocidad. Pide el mismo token que la API. **No puede quitar la instalación que la sirve** (apagaría la propia página): desinstala desde el panel o desde la terminal del contenedor.

Desde el host:

```bash
pct exec 101 -- /opt/veritmo-program/veritmo service status      # cómo va
pct exec 101 -- systemctl restart veritmo                         # reiniciarlo
```

Veritmo arranca con el contenedor y se reinicia solo si falla. El programa está en `/opt/veritmo-program` y la instalación (su base de datos, `bin/`, el enlace `models`) en `/opt/veritmo`.
**Actualizar Veritmo** no está automatizado: descomprime el archivo de una release más nueva sobre `/opt/veritmo-program` y reinicia el servicio (al arrancar pone al día su base de datos);
`veritmo setup --unattended --dir /opt/veritmo` otra vez añade lo que ofrezca la versión nueva.

## Copias de seguridad

Una copia o una instantánea del contenedor guarda el sistema, el programa y la base de datos de la instalación: poco, porque el contenedor es ligero. Las carpetas compartidas **no** están en ella (es a
propósito): hacer su copia es cosa tuya. El token de acceso está en el contenedor (`/etc/veritmo/env`).

## Deshacerlo

El script termina imprimiendo cómo deshacer lo que hizo, y el registro (`/var/log/veritmo-lxc.log`) lo lista:

- **El contenedor:** `pct stop <id> && pct destroy <id>`. Las carpetas compartidas no se borran.
- **El volumen que creó:** desmóntalo, borra su línea de `/etc/fstab` y `lvremove`.
- **El driver del host:** `nvidia-installer --uninstall`, borra los tres ficheros `veritmo-nvidia.*` que escribió en `/etc/modprobe.d`, `/etc/modules-load.d` y `/etc/udev/rules.d`, y
  `update-initramfs -u -k all`. Una copia de cualquier fichero que sustituyó está a su lado como `.veritmo-bak-<fecha>`.

## Si algo sale mal

| Qué ves | Por qué, y qué hacer |
|---|---|
| `Secure Boot está activo` | El módulo del driver se rechazaría. Desactívalo en la BIOS/UEFI de la máquina física, o firma el módulo, o usa `--gpu none`: mira [Secure Boot](#secure-boot). No se cambió nada. |
| `ninguna versión de NVIDIA … soporta tu tarjeta` | Ningún driver de la rama que pide tu kernel lista tu tarjeta: prueba `--nvidia-driver VER` o `--gpu none`. No se instaló nada. |
| `las fuentes de apt hablan de otro Debian` | Tu `/etc/apt` mezcla versiones (un `bookworm` sobrante en un Debian 13): arréglalo primero. |
| `the container cannot write in /mnt/…` | La carpeta del host pertenece a otro usuario que el root del contenedor. Ver [quién puede escribir](#carpetas-compartidas). |
| `Driver/library version mismatch` | El driver del host cambió después de crear el contenedor: `--update-gpu`. |
| El contenedor no tiene red | El puente, la puerta de enlace o el DNS: `--bridge`, `--ip` con `--gw`, `--dns`. |
| `el contenedor N ya existe` | Elige otro `--id`; nunca toca uno que existe. |
| El servidor pide un token en `/setup/` | Es a propósito: ábrela como `/setup/?t=<token>`. |

## Qué se ha probado y qué no

Las piezas se probaron por separado, en Linux: la instalación sin pantalla, el servicio con systemd (reinicio tras matarlo, token conservado), la página en `/setup/` detrás del token (con un
navegador real), las carpetas compartidas (modelos y lo generado) y el límite de memoria de un cgroup. El script se probó con `--dry-run` y contra un **Proxmox simulado** que reproduce una
máquina con una tarjeta libre junto a otra que es de una máquina virtual, una tarjeta reservada a vfio, Secure Boot activo, un driver que no soporta la tarjeta, fuentes de apt de otro Debian,
carpetas con el propietario equivocado y un pool con y sin sitio.

**Se ha ejecutado en un host de Proxmox real**, el de quien lo escribió: Proxmox VE 9.2, kernel 7.0.6, una RTX 5060 Ti (Blackwell) junto a una RTX 4070 que es de una máquina virtual, con Secure Boot desactivado en el firmware de la placa. El driver (580.196.11, módulos abiertos y DKMS) compiló, la tarjeta llegó al contenedor y `nvidia-smi` dentro la mostró, y funcionaron el volumen compartido, el servicio, el cartel de entrada y el enlace corto a la aplicación. **Falta confirmar en hardware real:** un contenedor con privilegios, las carpetas de red (NFS y SMB), SSH con clave, mantener Secure Boot con un módulo firmado (la opción B de arriba) y una tarjeta que no sea Blackwell. Se agradece que cuentes qué pasó en el tuyo.

Se escribió con la documentación de NVIDIA y con lo que hacen otras herramientas de Proxmox como referencia, ProxMenux sobre todo: mira [los agradecimientos](THANKS.es.md).
