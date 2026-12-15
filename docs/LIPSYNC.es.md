# Lip sync (experimental)

[← Volver al README](../README.md) · [English version](LIPSYNC.md)

> **Lip sync is experimental and the result is poor (the mouth is redrawn at low resolution and can look soft or pasted on). Leave it off unless you want to try it.**
>
> En castellano: es experimental y el resultado es malo (la boca se redibuja a baja resolución y puede verse borrosa o pegada). Déjalo apagado salvo que quieras probarlo. La frase en inglés es la que dice el servidor en todas partes.

Re-sincroniza la boca de un clip con una voz usando MuseTalk 1.5 (el port en C# de `dotnet/musetalk`, sin Python en ejecución). En un videoclip se puede pedir para los planos en los que el cantante sale en cámara mientras se canta una línea. Está **apagado por defecto**, en todo proyecto, escena y petición.

Existe porque es el único modelo de lip sync que cabe en las tarjetas de este proyecto (LongCat y Wan S2V no corren en ellas, ver [LIPSYNC_STUDY.md](LIPSYNC_STUDY.md)). Lo que hace: encuentra la cara, redibuja un recorte de 256x256 de la zona de la boca con la voz y lo pega. Espera un parche borroso en vídeo estilizado, poco movimiento en letras rápidas y ningún cambio donde no se encuentra cara.

## Instalar

1. El servicio (2,1 GB con el runtime de CUDA de NVIDIA, de los que 1,7 GB se descargan la primera vez y se guardan; un `get-services.sh` normal no lo compila):

   ```bash
   bash scripts/get-services.sh --only musetalk
   ```

   Una copia de Veritmo sin la carpeta `dotnet/` lo compila desde un clon del repositorio `musetalk`: `VERITMO_SERVICES_SRC=<carpeta que contiene el clon, llamado musetalk> bash scripts/get-services.sh --only musetalk`.

2. Los modelos. Se **hacen, no se descargan**: nadie los aloja, y los datos con los que se entrenó el UNet (HDTF) tienen un riesgo de licencia que asume quien los hace (`dotnet/musetalk/THIRD_PARTY.md`). Hace falta Python 3.11, una vez, y unos 4 GB de descargas (los pesos de PyTorch, en revisiones fijas) y 5,3 GB de disco para el resultado:

   ```bash
   bash scripts/export-lipsync-models.sh        # escribe models/musetalk (fp32 y fp16) y models.json
   ```

3. Arráncalo desde la pantalla **Entorno** (no arranca solo, ni lo arranca una ejecución). Necesita unos 11 GB libres en una tarjeta (pico medido 10,1 GB en una RTX 4070; las tarjetas de 8 GB no se midieron y no se soportan).

## Usar

- `POST /api/projects/{id}/songs/{track}/{variant}/chop/project` con `"lipsync": true` marca las escenas de los planos en los que el cantante sale en cámara mientras se canta **y el director escribió un tamaño de plano `close` o `medium`**: un plano `wide` o `detail` no se marca (la cara es demasiado pequeña o sale cortada) y los `warnings` dicen de qué pieza. Una pieza sin tamaño de plano se marca, con un aviso, porque no se conoce su escala. Los `warnings` de la respuesta llevan la frase de arriba y `lipsync_scenes` dice cuántas escenas se marcaron.
- En un `scenes.yaml`, `lipsync: true` en una escena lo pide para esa escena, sin restricción de plano: decides tú.
- Para apagarlo, quita la marca: el vídeo vuelve al clip de antes de la re-sincronización, sin redibujar nada.

El propio servicio deja un clip como está, también en una escena marcada a mano, cuando la cara mide menos de unos 100 px de alto en la mayoría de los fotogramas o no aparece durante más de lo que cubre `--face-hold` (12 fotogramas por defecto, medio segundo): un clip nunca se redibuja a medias, y la ejecución dice cuál de las dos cosas fue.

Si el servicio está parado, faltan modelos o demucs, o un clip no tiene cara, el plano conserva su clip y la ejecución dice por qué: el lip sync nunca hace fallar una ejecución.

## Lo que cuesta

En una RTX 4070 un verso de 5 s tarda unos 12,5 s (el original en Python, 64 s); un clip de 2 s, 5,6 s en fp16 y 7,0 s en fp32; en CPU, unos 1,6 s por fotograma, por eso no se ofrece sin tarjeta. El servicio hace un clip cada vez.
