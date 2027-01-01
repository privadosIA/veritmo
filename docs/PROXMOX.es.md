# Veritmo en un contenedor de Proxmox

[← Volver al README](../README.md) · [English version](PROXMOX.md)

Mucha gente que usa Proxmox prefiere un contenedor LXC a una máquina virtual o a Docker: arranca al instante, comparte la memoria y el disco del host, se copia y se
instantánea como cualquier otro invitado y, a diferencia de una VM con la tarjeta pasada entera, **varios contenedores pueden usar la misma tarjeta NVIDIA** (Veritmo,
Ollama, un servidor multimedia). `scripts/proxmox/veritmo-lxc.sh` crea uno, y está escrito para quien no sabe nada de tarjetas, drivers ni LVM: **mira tu máquina, te cuenta
lo que encontró, te propone y te pregunta antes de cambiar nada**.

Crea un contenedor **ligero**: el sistema y el programa. Lo arranca y **te da la dirección de su página `/setup/` y una clave**: qué instalar, las licencias y las descargas
se eligen allí, en el puerto 4666, y al acabar ese mismo puerto sirve el panel (`--features essential` instala desde el propio script). En el contenedor quedan el
programa, los motores y la base de datos. Lo pesado vive en **carpetas de fuera** que se montan dentro: los modelos (casi todo el peso) y lo que genera Veritmo (vídeos,
música, imágenes, que crece con el uso). No se copian al contenedor, sobreviven a él y varios contenedores pueden usar los mismos modelos.

## El comando

Ejecútalo en el host de Proxmox, como root, en una terminal. Léelo antes (es un script de shell que crea invitados y, si se lo permites, instala un driver):

```bash
curl -fsSLO https://raw.githubusercontent.com/privadosIA/veritmo/main/scripts/proxmox/veritmo-lxc.sh
bash veritmo-lxc.sh --dry-run        # mira la máquina e imprime todo lo que haría; no hace nada de ello
bash veritmo-lxc.sh                  # lo mismo, guiado: pregunta y solo actúa cuando dices que sí
```

Habla español o inglés según el sistema (`--lang es|en` para elegir). En una terminal te enseña lo que encontró y pregunta lo poco que importa:

```
# las tarjetas gráficas de este equipo
  0000:00:02.0  Intel Graphics — libre: Proxmox sigue usándola para su pantalla y el contenedor la comparte · integrada: usa la memoria del equipo
  0000:02:00.0  GeForce RTX 4070 — es de la máquina virtual 100: no se toca · memoria desconocida
  0000:81:00.0  GeForce RTX 5060 Ti — libre: nadie la usa · memoria desconocida
  (lo que perdería la máquina virtual 100 y los pasos para liberar la tarjeta)
# esto es lo que voy a hacer en el host
  - instalar el driver NVIDIA 580.126.09 en el host (módulos abiertos, DKMS), bloquear nouveau y dejar cargado el módulo al arrancar
  - usar la carpeta /mnt/pve/nas/veritmo-models (la creo si no está; lo demás no se toca)
  - crear el contenedor 101 (16 GB de disco, 4 núcleos, 12288 MB) y arrancarlo con el host
  - pasarle la tarjeta GeForce RTX 5060 Ti (solo esa)
  ...
  - poner dentro solo el programa, como servicio: lo demás se instala en su página /setup/
¿Le damos? [s/N]
```

No se cambia nada antes de esa pregunta. **Sin terminal y sin `--yes` se niega a cambiar nada**, así que un script no puede darte una sorpresa. `--yes` acepta los valores por
defecto, pero los dos cambios más pesados hay que pedirlos por su nombre: `--install-host-driver` y `--make-share-volume`.

Al terminar comprueba que el servidor contesta e imprime la dirección de la página `/setup/`, la **clave** (el token de acceso; queda en `/etc/veritmo/env` dentro del
contenedor) y **cómo deshacer cada cosa que hizo**:

```
¡Listo! El programa está en marcha en el contenedor 101. Lo demás (elegir, aceptar licencias y descargar) se hace en su página:
  Instalación y gestión:   http://192.168.1.77:4666/setup/
  Veritmo (la aplicación, al acabar): http://192.168.1.77:4666/

  CLAVE DE ACCESO (no la compartas: da entrada completa a Veritmo; la página la pide la primera vez):
      <la clave>
```

Las direcciones no llevan la clave (una dirección con la clave dentro acaba pegada en chats y tickets): la clave sale una sola vez, aparte, con el aviso de no compartirla.

Necesita una release publicada de Veritmo que tenga el archivo de Linux (`veritmo-<versión>-linux-x64.tar.gz` con su `.sha256`; `--release vX.Y.Z` elige una) o la dirección de uno
que guardes tú (`--archive-url`, para un espejo o una bifurcación). El archivo se comprueba contra su SHA-256 antes de descomprimirse.

## Qué cambia y qué no cambia en tu host

Mientras trabaja, cada paso de la ejecución real dice dónde va («Paso 3 de 8»), qué descarga (el driver de NVIDIA pesa unos 350 MB, las herramientas de compilar unos 250 MB) y
cuánto tarda; la salida larga y ruidosa del instalador de NVIDIA va al registro (`/var/log/veritmo-lxc.log`), y solo un fallo enseña sus últimas líneas.

| Siempre | Solo si dices que sí |
|---|---|
| Crea un contenedor y añade las líneas de su tarjeta y de sus montajes al fichero de ese contenedor en `/etc/pve/lxc/` | Instala el driver de NVIDIA en el host (y bloquea `nouveau`) |
| Escribe un registro de todo lo que hizo (`/var/log/veritmo-lxc.log`) | Crea un volumen LVM-thin para los modelos y lo generado, lo formatea y lo añade a `/etc/fstab` |
| Copia cada fichero que edita antes de editarlo (`<fichero>.veritmo-bak-<fecha>`) | Cambia el propietario de una carpeta compartida (`--fix-permissions`: solo la carpeta, nunca lo de dentro) |

**Nunca** toca una tarjeta que sea de una máquina virtual, nunca cambia una VM, nunca borra nada, y nunca crea una carpeta compartida que tú hayas nombrado con
`--share-models`/`--share-media` (son montajes que preparas tú: los comprueba y dice si no pueden funcionar). Dentro de una carpeta de red solo crea sus dos carpetas, y
allí nunca hace `chown` ni `chmod`. Un contenedor que ya existe solo lo cambia si se lo pides (`--update-gpu`, `--update-banner`).

## Las tarjetas gráficas

Lista todas las tarjetas (NVIDIA, Intel, AMD) con su memoria y de quién es cada una: *libre*, *la usa el driver del host*, *reservada para pasarla (vfio)* o *es de la
máquina virtual N* (también cuando la VM la nombra por un mapeo de recursos de Proxmox). En una terminal marcas una, varias o ninguna; las NVIDIA libres vienen marcadas.
Sin ventanas: `--gpu auto` (las NVIDIA libres; la integrada solo si el equipo no tiene ninguna NVIDIA), `--gpu all` (todas las libres), `--gpu nvidia`, `--gpu none`, o
`--gpu-device DIRECCIÓN`, repetido para varias. La memoria de una NVIDIA solo se sabe cuando el host ya tiene su driver.

**La tarjeta de una máquina virtual** se ve, no se puede marcar y no se toca nunca. El script dice qué máquina la tiene, qué pierde esa máquina sin ella y cómo liberarla:
apagar la VM, `qm set <vm> --delete hostpci0`, devolver la tarjeta a Proxmox (en [ProxMenux](https://github.com/MacRimi/ProxMenux), comando `menu`:
*Hardware: GPUs and Coral-TPU* > *Switch GPU Mode (VM <-> LXC)*; o a mano, quitar sus ids de `options vfio-pci ids=` y ejecutar `update-initramfs -u -k all`),
**reiniciar Proxmox** y volver a ejecutar el script o `--update-gpu --id <contenedor> --gpu all`.

**La integrada** (o una Intel o AMD) entra por `/dev/dri`: solo su nodo de render, con el grupo que tiene en el host. El host conserva su driver y su pantalla. Es lenta
para este trabajo y, si es integrada, usa la memoria del equipo. El contenedor recibe el cargador de Vulkan y los drivers de Mesa. Si además hay una NVIDIA, los motores
usan la NVIDIA y la integrada no trabaja: `/setup/` no deja elegir tarjeta, porque nada haría que los motores obedecieran.

Si la tarjeta libre no tiene driver en el host, ofrece instalar uno. Es lo más invasivo que hace, así que te cuenta qué implica (un módulo del kernel compilado en tu host, unos minutos) y
espera un sí. Antes de instalar nada comprueba, en este orden:

- **Secure Boot.** Si está activo, el kernel solo carga módulos firmados y el que se compila no lo está, así que no funcionaría: lo dice y se detiene sin haber cambiado nada (o sigue
  sin la tarjeta NVIDIA, si no la habías pedido).
- **Que el driver soporte tus tarjetas.** Un driver puede compilar e instalarse perfectamente y aun así rechazar la tarjeta al arrancar. El script lee la lista de tarjetas soportadas de
  NVIDIA para cada versión candidata, busca el identificador PCI de cada tarjeta elegida (una RTX 5060 Ti es `10de:2d04`) y no instala nada si ninguna las soporta todas.
- **Que la versión compile con tu kernel.** Parte de la rama más antigua que lo hace (la 580 para el kernel 6.17 y todos los 7.x), para que un kernel nuevo de Proxmox no reciba un driver
  que no puede compilar. `--nvidia-driver VER` elige otra.
- **Que las fuentes de paquetes del sistema sean coherentes**, si tiene que instalar herramientas de compilación: unas fuentes que nombran otro Debian que el que usas mezclarían dos
  versiones, y se detiene antes.

El driver es el instalador de NVIDIA, **con los módulos abiertos del kernel** (los únicos que soportan las tarjetas Blackwell, como la serie RTX 50) y DKMS, de modo que se recompila solo al
cambiar el kernel. El módulo se carga enseguida: sin reiniciar. Una tarjeta que vfio haya reclamado no la toca el driver (el script pide al sistema que vfio vaya primero).
Una tarjeta de una máquina virtual que vfio **no** tenga reservada desde el arranque la cogería el driver nuevo hasta que arranque la VM: el script lo dice en el plan.

Después el contenedor recibe cada tarjeta **por su número de dispositivo**, no por el orden en que la lista `nvidia-smi` (no siempre coinciden), y **dentro del contenedor el userland de NVIDIA
exactamente de la misma versión**, sin módulo del kernel. Una versión distinta detiene CUDA con `Failed to initialize NVML: Driver/library version mismatch`, así que **después de actualizar el
driver del host**, o de liberar una tarjeta (los números pueden cambiar), pon al día el contenedor. Para cada caso de un equipo que cambia (una tarjeta añadida, una quitada, Docker) mira [Cuando tu equipo cambia](INSTALL.es.md#cuando-tu-equipo-cambia):

```bash
bash veritmo-lxc.sh --update-gpu --id 101             # las mismas tarjetas, con los números y el userland de hoy
bash veritmo-lxc.sh --update-gpu --id 101 --gpu all   # y todas las que estén libres ahora
```

Sabe qué tarjetas tiene el contenedor por `/etc/veritmo-lxc/<id>.cards` en el host. Una tarjeta que haya vuelto a una máquina virtual se quita del contenedor y no se toca.

La tarjeta se comparte, no se divide: su memoria es la misma para todos los contenedores que la usan, así que Veritmo, Ollama y el resto compiten por ella.

## Una tarjeta por turnos con una máquina virtual

Caso habitual: la RTX de la máquina en la que juegas está parada casi todo el día. Con `--share-gpu-with-vm VMID` Veritmo puede usar **la tarjeta de esa máquina mientras la
máquina está apagada**, y la máquina la conserva como siempre (su línea `hostpci` no se toca):

```bash
bash veritmo-lxc.sh --share-gpu-with-vm 100 --id 101        # un contenedor que ya existe (hecho por este guion o por ProxMenux)
bash veritmo-lxc.sh --share-gpu-with-vm 100                 # en el contenedor que haga esta pasada
bash veritmo-lxc.sh --stop-sharing-gpu --id 101             # deshacerlo todo
```

- **Al encender la máquina, Veritmo se PARA.** Un gancho de la máquina (su `pre-start`) detiene el contenedor, lo que estuviera generando se corta, y devuelve la tarjeta a `vfio-pci`.
  Si algo aún la tiene (un proceso, o `nvidia_drm` llevando la pantalla de Proxmox) **no** la suelta y la máquina no arranca: nunca se fuerza.
- **Veritmo coge la tarjeta al arrancar** si la máquina está apagada (un gancho del contenedor). Con la máquina encendida arranca con las demás tarjetas, y por esto nunca falla.
- **En una instalación nueva, o con `--resume`**, si la máquina está apagada el guion reinicia el contenedor al final para que coja la tarjeta, comprueba con `nvidia-smi` dentro que la ve y espera a que Veritmo conteste otra vez antes de dar la instalación por terminada. Si la máquina está encendida no toca nada y te dice cómo cogerla después (`pct stop <id> && pct start <id>`). En un contenedor que ya existe y está en uso nunca lo reinicia: solo lo dice.
- **Quién arranca con Proxmox** se pregunta (`--turn-boot vm|container|keep`): la máquina (Veritmo lo enciendes tú), Veritmo (la máquina la enciendes tú), o dejarlo como
  está, que es lo que hace `--yes`. Que arranquen los dos a la vez no rompe nada: el segundo gana y el otro se para.
- **Memoria:** con dos tarjetas dale al contenedor unos 20 GB para que trabajen a la vez (`pct set <id> --memory 20480`); el guion lo dice cuando tiene menos.
- Para esta tarjeta **no** se activa el modo persistente (ver abajo): con él el driver no la soltaría. Si lo tenía, se apaga en el acto y se quita de la unidad del arranque, y `--stop-sharing-gpu` se lo devuelve. La tarjeta se nombra por su dirección PCI, nunca por su número.
- Los ganchos (snippets del almacenamiento `local`) y el script que pasa la tarjeta (`/usr/local/sbin/veritmo-turn`) se escriben en el disco del propio host, nunca en una
  carpeta de red: los ejecuta root. No cambia nada de `/etc/modprobe.d`: al reiniciar Proxmox, la tarjeta queda como diga la configuración de la máquina. `--stop-sharing-gpu`
  devuelve el arranque con Proxmox de los dos, quita los ganchos, el script y la línea del dispositivo, y devuelve la tarjeta a la máquina. `veritmo-turn <conf> status` dice quién la tiene.

**Cuando la máquina tiene la única tarjeta NVIDIA** (el caso habitual) el contenedor no tiene nada de NVIDIA, y compartir no es solo una línea de dispositivo: el guion lo
prepara del todo, con la máquina **apagada** (si está encendida lo dice, no cambia nada y te dice que la apagues y vuelvas a ejecutar). Ofrece instalar el driver en el host
si no lo hay (`--install-host-driver`), coge la tarjeta, escribe los dispositivos y los permisos en el contenedor, instala dentro el userland de la versión del driver del
host (no si el contenedor ya lo trae, como puede pasar con uno hecho con ProxMenux) y comprueba `nvidia-smi` dentro. `nvidia` y `nvidia_uvm` se cargan al arrancar Proxmox, con
la tarjeta en la máquina, para que exista `/dev/nvidia-uvm`. `--stop-sharing-gpu` quita solo lo que se escribió para esto (sus líneas en el contenedor y el fichero de módulos);
el userland de dentro y el driver se quedan, y dice cómo quitar el de dentro.

Su estado está en `/etc/veritmo-lxc/turn-<contenedor>.conf`. `--update-gpu` respeta la tarjeta por turnos.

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

El script mira primero **lo que Proxmox ya tiene montado** (NFS y SMB: los montajes, `/etc/fstab`, los almacenamientos de `storage.cfg` y `/mnt/pve/*`) y de cada uno
enseña servidor, ruta, sitio libre, si el usuario del contenedor puede escribir y si ya hay modelos nuestros; el que los tiene va el primero. Un NAS que no responde sale
como *no responde* a los pocos segundos y no cuelga el script; en uno sin montar no se escribe nunca (llenaría el disco del propio Proxmox). Después vienen un disco de
Proxmox (un volumen nuevo, o un disco de `/mnt/pve`), montar otro NAS y dentro del contenedor.

En el sitio que elijas usa **carpetas propias, `veritmo-models` y `veritmo-media`**, nunca la raíz del NAS; las dos pueden ir al mismo sitio, y lo que ya hay allí, y su
montaje, se quedan como están. `--folder /mnt/pve/nas` es la forma de decirlo sin ventanas. `--share-models` y `--share-media` siguen admitiendo una carpeta exacta (a la
raíz de una carpeta de red se le pone la subcarpeta dentro). Todas se montan con `backup=0`: **una copia de seguridad de Proxmox del contenedor no las incluye**, así que
haz su copia como haces con el resto de tu almacenamiento.

La carpeta de lo generado llega al servicio como `MEDIA_DIR` y la de modelos como `MODELS_DIR`, y `models/` de la instalación es un enlace a ella, para que lo que
descargue `/setup/` se escriba allí.

**Si no tienes carpetas**, en una terminal ofrece crear un volumen para ellas en tu pool LVM-thin: un tamaño (hasta 400 GB y nunca más del 70 % de lo libre), formateado como ext4,
montado en `/mnt/veritmo`, con una entrada en `fstab` que no detiene el arranque si falla. `--make-share-volume 400G` lo pide sin terminal. Un volumen thin solo ocupa lo que se escribe,
pero un pool que se llena tira abajo lo demás que hay en él: por eso el tamaño es un máximo y se programa `fstrim`, para devolver lo que borres. Sin pool, el contenedor guarda los modelos
dentro y necesita un `--disk` mayor (o `pct resize <id> rootfs +100G`).

**Un volumen viejo y una carpeta de red a la vez.** Con `--dry-run` o `--yes` (sin ventanas) no se pregunta nada, así que si el volumen `veritmo-share` de otra vez está ahí *y* Proxmox
tiene carpetas de red montadas, el guion no usa ninguna y lo dice: los modelos irán dentro del contenedor. Pide el volumen viejo con `--reuse-share-volume`, o una carpeta de red con
`--share-models`/`--share-media` (o `--mount-models`/`--mount-media`). Las ventanas con preguntas solo salen sin `--dry-run` ni `--yes`, en una terminal.

**Quién puede escribir.** Es la parte que más suele fallar. En un contenedor **sin privilegios** (el de por defecto) el root del contenedor no es el root del host: es un
identificador de usuario alto, `100000` salvo que tu `/etc/subuid` diga otra cosa.

- **Una carpeta de red (NFS, SMB).** Quién puede escribir lo decide el servidor, así que el script lo prueba: escribe y borra un fichero pequeño con ese usuario. Si no
  puede, lo dice antes de crear nada. Arréglalo en el NAS (NFS: exporta con `all_squash,anonuid=100000,anongid=100000`). Un almacenamiento SMB montado por Proxmox da sus
  ficheros al root del host: deja que el script monte él el recurso (`--mount-models smb://... --mount-media smb://...`), sin tocar el montaje de Proxmox.
- **Una carpeta de un disco local.** Las subcarpetas del script se crean y se dan al root del contenedor. Una carpeta exacta tuya que sea de otro usuario no se cambia:
  te dice el comando (`chown 100000:100000 /tank/veritmo/models`), y `--fix-permissions` lo ejecuta, **solo sobre la carpeta**.
- **`--privileged`.** El root del contenedor es el root del host: no hay propiedad que cambiar y hay menos aislamiento.

**Varios contenedores pueden usar la misma carpeta de modelos.** No dejes que dos descarguen el mismo modelo a la vez: no se coordinan. **Desinstalar uno nunca borra los
modelos compartidos**: otro contenedor puede necesitarlos. Para liberar el espacio, bórralos tú de la carpeta.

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
- **Las tarjetas**: una ventana con una casilla por cada tarjeta que se puede dar; las de una máquina virtual se explican en una ventana aparte y no se pueden marcar.
- **Qué instalar**: solo el programa (recomendado: lo demás en `/setup/`), o el paquete esencial desde el script.
- **Dónde van los modelos y lo generado**: primero las carpetas de red que Proxmox ya tiene, luego un disco de este Proxmox, una carpeta que escribas, **un NAS por NFS**
  o **una carpeta de red Samba/SMB** que el script monta por ti (`--mount-models nfs:SERVIDOR:/ruta` o `smb://SERVIDOR/recurso`, `--smb-credentials FICHERO`; una línea en
  `/etc/fstab`, con copia antes), o dentro del contenedor. Lo generado puede ir al mismo sitio que los modelos, en su propia carpeta.

El primer enlace, **Veritmo (la aplicación)**, es `http://<ip>:4666/`: la página pide la clave la primera vez (la dirección se deja en blanco) y la guarda en el navegador. (Un enlace con la clave dentro, `http://<ip>:4666/?t=<token>`, sigue funcionando: el servidor guarda el token y te lleva a la aplicación ya conectada, pero el guion no lo imprime así.)

Al entrar en el contenedor (consola o SSH) un cartel muestra **las dos páginas**: `http://<ip>:4666/` (Veritmo) y `http://<ip>:4666/setup/` (instalación y gestión), la clave una vez, aparte y con el aviso de no compartirla, si el
servicio está en marcha, la tarjeta, el sistema, el nombre y la IP. El script imprime lo mismo al final. Los textos de Ubuntu se apartan a `/etc/update-motd.d.disabled` (devuélvelos para recuperarlos). Para poner el cartel en un contenedor hecho antes: `bash veritmo-lxc.sh --update-banner --id <id>`.

## Las opciones

`bash veritmo-lxc.sh --help` las tiene todas. Las que la gente cambia:

| Opción | Qué | Por defecto |
|---|---|---|
| `--id`, `--hostname`, `--storage` | El contenedor y dónde está su disco | siguiente id libre, `veritmo`, el primer almacenamiento que admite contenedores |
| `--disk`, `--cores`, `--memory` | Tamaño | 16 GB, 4 núcleos, memoria según las tarjetas (abajo) |
| `--resume N`, `--discard N` | Seguir con un contenedor que una vez anterior dejó a medias, o borrarlo | pregunta, si hay uno |
| `--bridge`, `--vlan`, `--ip`, `--gw`, `--dns` | Red | `vmbr0`, DHCP |
| `--share-gpu-with-vm VMID`, `--turn-gpu`, `--turn-boot`, `--stop-sharing-gpu` | La tarjeta de una máquina virtual, por turnos (ver [arriba](#una-tarjeta-por-turnos-con-una-máquina-virtual)); deshacerlo | ninguna |
| `--gpu auto\|nvidia\|all\|none`, `--gpu-device 0000:81:00.0` (repetible) | Las tarjetas | `auto`: las NVIDIA libres; la integrada si no hay ninguna NVIDIA |
| `--install-host-driver`, `--nvidia-driver VER` | Permitir el driver en el host; elegir su versión | no permitido; una que soporte tu tarjeta y tu kernel |
| `--folder`, `--share-models`, `--share-media` | Un sitio para las dos (nuestras subcarpetas), o carpetas exactas del host | se ofrece un volumen, o dentro del contenedor |
| `--make-share-volume SIZE`, `--share-mount` | Crear el volumen | no se crea, montado en `/mnt/veritmo` |
| `--reuse-share-volume` | Usar el volumen `veritmo-share` de otra vez (sin ventanas no se usa si Proxmox tiene carpetas de red) | se pregunta en una ventana, o se usa si no hay carpeta de red |
| `--program-only`, `--features` | Solo el programa, o instalar `essential`, `all` o ids desde aquí | solo el programa |
| `--release`, `--archive-url` | Qué Veritmo | la última release |
| `--privileged`, `--fix-permissions` | Ver las carpetas compartidas | sin privilegios, nada se cambia |
| `--root-password-file`, `--user`, `--user-password-file`, `--plain` | La contraseña de root, un usuario extra con sudo, texto en vez de ventanas | se pregunta en una ventana |
| `--mount-models`, `--mount-media`, `--smb-credentials` | Carpetas de red (NFS, SMB) montadas por ti | ninguna |
| `--yes`, `--dry-run`, `--lang` | Sin preguntas; solo imprimir; idioma | pregunta; lo hace; el del sistema |

**Cuánta memoria y disco.** Sin `--memory` el guion propone 4 GB para el sistema, 8 GB por cada tarjeta NVIDIA y 4 GB para una integrada (20 GB con dos NVIDIA), y deja a Proxmox
un cuarto de la RAM del servidor (4 GB como mínimo). Con menos, las tarjetas trabajan de una en una en vez de a la vez: un vídeo de cuatro escenas tardó 2:51 con 8 GB y 1:35 con 20 GB, con
dos tarjetas. El guion avisa cuando el servidor no puede dar lo que las tarjetas piden. El límite de memoria del contenedor es la RAM con la que trabaja Veritmo: `veritmo machine` dentro la informa y el servidor no añade un segundo límite propio. Dale lo
que necesiten los modelos que vayas a usar (mira [la tabla de qué corre con cuánta memoria](INSTALL.md#what-runs-with-how-much-video-memory)): un modelo se copia a la RAM además de a la tarjeta
mientras carga.

**Si se corta.** Antes de crear nada el guion comprueba que el paquete contesta (unos segundos: la red del host, o la máquina que sirve `--archive-url`) y, cuando el contenedor tiene
red, lo comprueba otra vez desde dentro, porque el cortafuegos de Proxmox puede cortar solo ahí (la plantilla de Ubuntu no trae `curl`: el guion lo instala antes, con los certificados; si no puede, lo dice, y nunca culpa al cortafuegos). Si después se corta, el contenedor se queda, con la etiqueta `veritmo-incomplete`, y el
guion dice por dónde iba y cómo seguir (`--resume N`, con las mismas opciones) o empezar de nuevo (`--discard N`; solo borra un contenedor con esa etiqueta y nunca las carpetas
compartidas). Una segunda ejecución sin opciones lo encuentra y pregunta. La etiqueta desaparece al acabar el último paso.

**Si la página va lenta.** Leer la máquina (`/setup/`, la pantalla) pregunta varias veces a `nvidia-smi` y, con el modo persistente del driver apagado, cada llamada arranca el driver
otra vez: segundos en un contenedor. El guion activa el modo persistente en el host para las tarjetas que le da al contenedor (y en cada arranque, con la unidad
`veritmo-nvidia-pm.service`), y el servidor guarda lo que no cambia (nombres, memoria, versiones) y pregunta la memoria libre una sola vez durante un rato. Para ver dónde se va el tiempo:
`VERITMO_TOKEN=<clave> bash scripts/measure-environment.sh` (necesita `curl`), y arranca el servidor con `VERITMO_LOG_SMI=1` para tener en el registro cada llamada real a `nvidia-smi` y lo que tardó.

## Gestionarlo

La página que gestiona la instalación la sirve el propio Veritmo en `http://<dirección>:4666/setup/?t=<token>`: qué está instalado y cuánto ocupa, el nivel de la máquina, añadir funciones, las
pruebas de velocidad. Pide el mismo token que la API. **No puede quitar la instalación que la sirve** (apagaría la propia página): desinstala desde el panel o desde la terminal del contenedor.

Desde el host:

```bash
pct exec 101 -- /opt/veritmo-program/veritmo service status      # cómo va
pct exec 101 -- systemctl restart veritmo                         # reiniciarlo
```

Veritmo arranca con el contenedor y se reinicia solo si falla. El programa está en `/opt/veritmo-program` y la instalación (su base de datos, `bin/`, el enlace `models`) en `/opt/veritmo`.
**Actualizar Veritmo** no está automatizado: descomprime el archivo de una release más nueva sobre `/opt/veritmo-program` (`tar -xz --no-same-owner --strip-components=1 -C /opt/veritmo-program -f veritmo-<versión>-linux-x64.tar.gz`) y reinicia el servicio (al arrancar pone al día su base de datos);
lo que ofrezca la versión nueva se añade desde `/setup/`.

**Las librerías del sistema no se actualizan solas**: ni el archivo de Veritmo ni `/setup/` las tocan, y un contenedor que se creó antes de que hicieran falta no las tiene (a Blender le faltaban `libSM.so.6` y `libICE.so.6` hasta que se instaló `libsm6`). Entorno lo dice como «está, pero no arranca», con la librería que falta y el paquete que la trae, y `/setup/` lo avisa al terminar la instalación. Las que hacen falta hoy, de una vez (las que ya estén no se tocan), dentro del contenedor:

```bash
apt-get update && apt-get install -y --no-install-recommends libnss3 libatk-bridge2.0-0 libcups2 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 libpango-1.0-0 libcairo2 libasound2t64 libsm6
```

## Copias de seguridad

Una copia o una instantánea del contenedor guarda el sistema, el programa y la base de datos de la instalación: poco, porque el contenedor es ligero. Las carpetas compartidas **no** están en ella (es a
propósito): hacer su copia es cosa tuya. El token de acceso está en el contenedor (`/etc/veritmo/env`).

## Deshacerlo

El script termina imprimiendo cómo deshacer lo que hizo, y el registro (`/var/log/veritmo-lxc.log`) lo lista:

- **El contenedor:** `pct stop <id> && pct destroy <id>`. Las carpetas compartidas no se borran.
- **La tarjeta por turnos:** `bash veritmo-lxc.sh --stop-sharing-gpu --id <id>` (la tarjeta vuelve a la máquina; se van los ganchos, el script y la línea del dispositivo).
- **El volumen que creó:** desmóntalo, borra su línea de `/etc/fstab` y `lvremove`.
- **El driver del host:** `nvidia-installer --uninstall`, borra los tres ficheros `veritmo-nvidia.*` que escribió en `/etc/modprobe.d`, `/etc/modules-load.d` y `/etc/udev/rules.d`, y
  `update-initramfs -u -k all`. Una copia de cualquier fichero que sustituyó está a su lado como `.veritmo-bak-<fecha>`.

## Si algo sale mal

Para pedir ayuda, pega el final de `journalctl -u veritmo -n 200 --no-pager` (dentro del contenedor: `pct exec 101 -- journalctl -u veritmo -n 200 --no-pager`) y `/var/log/veritmo-lxc.log` del anfitrión. La clave de acceso no sale en ninguno (el servidor la deja fuera de su dirección salvo que su salida sea una terminal, y el guion no guarda ni la clave ni las contraseñas en su registro); si el contenedor lo hizo una versión anterior, cambia antes la clave: `pct exec 101 -- /opt/veritmo-program/veritmo service token --new`.

| Qué ves | Por qué, y qué hacer |
|---|---|
| `Secure Boot está activo` | El módulo del driver se rechazaría. Desactívalo en la BIOS/UEFI de la máquina física, o firma el módulo, o usa `--gpu none`: mira [Secure Boot](#secure-boot). No se cambió nada. |
| `ninguna versión de NVIDIA … soporta tu tarjeta` | Ningún driver de la rama que pide tu kernel lista tu tarjeta: prueba `--nvidia-driver VER` o `--gpu none`. No se instaló nada. |
| `las fuentes de apt hablan de otro Debian` | Tu `/etc/apt` mezcla versiones (un `bookworm` sobrante en un Debian 13): arréglalo primero. |
| `no puede escribir en ella` / `the container cannot write in /mnt/…` | El usuario del contenedor no puede escribir en esa carpeta. Ver [quién puede escribir](#carpetas-compartidas). |
| `no responde` | El NAS está apagado o no se llega: el script lo deja a los pocos segundos en vez de colgarse. |
| `Driver/library version mismatch` | El driver del host cambió después de crear el contenedor: `--update-gpu`. |
| El contenedor no tiene red | El puente, la puerta de enlace o el DNS: `--bridge`, `--ip` con `--gw`, `--dns`. |
| `el contenedor N ya existe` | Elige otro `--id`; nunca toca uno que existe. |
| El servidor pide una clave en `/setup/` | Es a propósito: las direcciones del final del guion no llevan la clave; se enseña una vez, aparte, y queda en `/etc/veritmo/env` dentro del contenedor. No la compartas. |
| `otro programa está usando apt` | El guion espera (hasta 5 minutos) a que acabe otro `apt`, `dpkg` o las actualizaciones de la noche; si sigue ocupado se para sin cambiar nada: vuelve a ejecutarlo cuando acabe. |
| CUDA deja de funcionar tras reiniciar Proxmox, con la tarjeta aún vista | Cambió el número de `/dev/nvidia-uvm`. Un servicio del host (`veritmo-lxc-majors.service`) lo renueva antes de que arranquen los contenedores; a mano: `/usr/local/sbin/veritmo-majors /etc/veritmo-lxc /etc/pve/lxc /proc/devices`, o `--update-gpu --id N`. |

## Qué se ha probado y qué no

Las piezas se probaron por separado, en Linux: la instalación sin pantalla, el servicio con systemd (reinicio tras matarlo, token conservado), la página en `/setup/` detrás del token (con un
navegador real), las carpetas compartidas (modelos y lo generado) y el límite de memoria de un cgroup. El script se probó con `--dry-run` y contra un **Proxmox simulado** que reproduce una
máquina con una tarjeta libre junto a otra que es de una máquina virtual, una tarjeta reservada a vfio, Secure Boot activo, un driver que no soporta la tarjeta, fuentes de apt de otro Debian,
carpetas con el propietario equivocado y un pool con y sin sitio.

**La tarjeta por turnos** salió de un script que sí se probó en el host real (una tarjeta de una máquina virtual pasando a Veritmo y volviendo a la máquina, y un reinicio de Proxmox). La versión general (`--share-gpu-with-vm`) también se probó en el host real, con dos tarjetas NVIDIA, el 30-12-2026: la instalación, `--resume`, la página `/setup/` y la tarjeta en los dos sentidos (la máquina arranca, Veritmo suelta la tarjeta y luego la recupera). **Sin probar en real:** un contenedor hecho con ProxMenux y una máquina con una sola tarjeta NVIDIA.

**Una versión anterior se ha ejecutado en un host de Proxmox real**, el de quien lo escribió: Proxmox VE 9.2, kernel 7.0.6, una RTX 5060 Ti (Blackwell) junto a una RTX 4070 que es de una máquina virtual, con Secure Boot desactivado en el firmware de la placa. El driver (580.196.11, módulos abiertos y DKMS) compiló, la tarjeta llegó al contenedor y `nvidia-smi` dentro la mostró, y funcionaron el volumen compartido, el servicio, el cartel de entrada y el enlace corto a la aplicación. **Solo probado contra el Proxmox simulado, falta confirmar en hardware real:** varias tarjetas, la integrada por `/dev/dri`, las carpetas de red (la detección, NFS y SMB), instalar solo el programa, `--update-gpu` cambiando tarjetas, un contenedor con privilegios, SSH con clave, mantener Secure Boot con un módulo firmado (la opción B de arriba) y una tarjeta que no sea Blackwell. Se agradece que cuentes qué pasó en el tuyo.

Se escribió con la documentación de NVIDIA y con lo que hacen otras herramientas de Proxmox como referencia, ProxMenux sobre todo: mira [los agradecimientos](THANKS.es.md).

**Carpetas.** `--models-dir` y `--media-dir` dan las primeras carpetas; con el contenedor en marcha, lo que se elija en el panel o con `veritmo folders` es la elección y gana a esas. Solo cuentan las carpetas que el contenedor ve: la comprobación da la línea `pct set N -mpX …` que monta una.
