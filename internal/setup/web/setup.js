'use strict';
// The page of `veritmo setup` (add-setup-wizard D2, D3): plain JavaScript, no framework and no build step, so it works before anything else is
// installed. Four screens: your machine, how, what, install. Nothing is downloaded or written until "Install" on the third.

const T = {
  es: {
    fitReady: 'listo', fitTight: 'justo', fitUnfit: 'no cabe', fitUnknown: 'no lo sabemos', modelsSummaryMore: 'Ver cuáles', fitNeedsProgram: 'falta el programa', fitIncomplete: 'incompleto', commercialYes: 'uso comercial: sí', commercialNo: 'uso comercial: no', commercialConditions: 'uso comercial: con condiciones', commercialUnknown: 'uso comercial: sin confirmar',
    featModelsMissingProgram: 'Modelos ya descargados (%MODELS%), falta el programa: quedan por bajar %LEFT%.', featModelsMissingProgramNoSize: 'Modelos ya descargados (%MODELS%), falta el programa.', nothingToGet: 'nada que bajar: ya lo tienes todo.', nothingChosen: 'no hay nada elegido.', sizeNotKnown: 'aún no sé cuánto pesa.', programsInstalled: 'ya instalado', featModelsThere: 'Modelos ya descargados en tu carpeta (%MODELS%).',
    foundTitle: 'Ya estaban en tu carpeta de modelos', foundLoading: 'Mirando tu carpeta de modelos…', foundFolder: 'Carpeta', foundIncomplete: 'incompleto', foundIncompleteWhy: 'Le faltan archivos o alguno pesa distinto de lo que dice el catálogo: no cuenta como instalado.', foundOthers: 'y %N% archivos más que no son de ningún modelo del catálogo (%SIZE%)', foundPartial: 'La carpeta tardó demasiado o es enorme: esto es lo que se pudo ver.', foundUnavailable: 'La carpeta de modelos no responde ahora mismo. Cuando vuelva, esta lista aparecerá aquí.',
    title: 'Instalación de Veritmo', step: ['Tu equipo', 'Cómo', 'Qué', 'Instalar'],
    inContainer: 'En un contenedor', folders: 'Dónde van los modelos y los resultados', folderModels: 'Modelos', folderResults: 'Resultados', folderNetwork: 'carpeta de red', folderLocal: 'disco', folderWritable: 'se puede escribir', folderPresent: 'modelos que ya están y no se descargan', folderNoBackup: 'Estas carpetas no van en la copia de seguridad del contenedor.',
    machine: 'Tu equipo', system: 'Sistema', cpu: 'Procesador', ram: 'Memoria', gpu: 'Tarjeta gráfica', noGpu: 'Sin tarjeta gráfica',
    driver: 'driver', disk: 'Disco libre', freeAt: 'en', features: 'Ver función por función', verdict: { yes: 'va bien', tight: 'justo', no: 'no cabe',
      experimental: 'experimental', 'yes-slow': 'cabe, más lento', 'tight-slow': 'justo, más lento', 'cpu-slow': 'lenta en CPU', 'cpu-impractical': 'horas en CPU', 'not-measured': 'sin medir' },
    cont: 'Continuar', back: 'Atrás', close: 'Cerrar', exit: 'Salir', closing: 'Cerrando…', closedTab: 'Ya puedes cerrar esta pestaña.', closedAfter: 'Hecho. El asistente ha terminado.', closedStopped: 'Instalación parada. Lo que se descargó se queda: al volver a instalar sigue por donde iba.', closedRemoved: 'Instalación parada y deshecha: se ha quitado lo que añadió esta vez. Lo que ya tenías y tus datos siguen donde estaban.', closedStay: 'Esta página es la del servidor de Veritmo, que sigue funcionando: solo se cierra la pestaña.', cdTitle: 'Parar la instalación', cdText: 'Se para ahora y el asistente se cierra. ¿Qué hago con lo que se ha puesto ya en tu equipo?', cdKeep: 'Parar y conservar lo descargado', cdKeepHint: 'Lo que ya se descargó se queda: al instalar otra vez continúa por donde iba.', cdRemove: 'Parar y quitar lo que ha añadido esta instalación', cdRemoveHint: 'Se borra solo lo que se añadió en esta vez. Lo que ya estaba instalado antes y tus datos no se tocan.', cdBack: 'Seguir instalando', exitFailed: 'No se pudo cerrar:', closed: 'Cerrado. No se ha instalado nada: ni un solo byte, palabra de scout.', openedClosed: 'Veritmo se abre en esta misma pestaña y sigue funcionando por su cuenta. Este asistente ya se ha cerrado (puedes cerrar la terminal). Para gestionar la instalación, hacer las pruebas o desinstalar, vuelve a ejecutar «veritmo setup».', nothing: 'Hasta que confirmes la instalación no se descarga ni se escribe nada.',
    noRelease: 'Esta versión aún no tiene una release de componentes: puedes ver tu equipo y el plan, pero no instalar.',
    how: 'Cómo instalarlo', native: 'Instalación nativa', nativeD: 'Veritmo y sus programas en una carpeta de tu equipo. Es lo recomendado.',
    docker: 'Docker', dockerD: 'Todo en contenedores con Docker Compose.', dockerNo: 'Docker no responde: si ya lo tienes, arranca su motor (OrbStack, Docker Desktop) y recarga la página. En Linux con tarjeta NVIDIA hace falta también su runtime.', dockerMac: 'En Mac, Docker no puede usar la GPU de Apple: todo iría solo con CPU y los servicios de música y 3D no arrancarían. Usa la instalación nativa, que sí usa Metal.',
    binaries: 'Programas ya compilados', binariesD: 'Se descargan comprobando su SHA-256.', binariesWin: ' No están firmados: Windows (SmartScreen) avisará.', binariesMac: ' No están firmados: macOS (Gatekeeper) avisará. En macOS 15 o posterior: Ajustes del Sistema › Privacidad y seguridad › Abrir igualmente.',
    build: 'Compilarlos yo', buildD: 'No se descarga ningún programa: la página muestra los comandos y no compila nada.',
    what: 'Qué instalar', folder: 'Carpeta de instalación', total: 'Ocupará', of: 'de', free: 'libres', unknownSize: 'tamaño desconocido en',
    licences: 'Licencias con condiciones', accept: 'Acepto', acceptTyped: 'Para instalar «%NAME%» escribe «%ID%» como aceptación explícita de su licencia%PARTS%.', acceptParts: ', de su política de uso aceptable y de las condiciones de territorio de arriba',
    loadMachine: 'Mirando tu equipo…', loadPlan: ['Mirando tu tarjeta…', 'Calculando qué cabe…', 'Comprobando el disco…', 'Casi está…'], loadManage: 'Leyendo lo que hay instalado…',
    commands: 'Comandos para compilar', toolsTitle: 'Lo que necesitas tener para compilar', toolsIntro: 'Esto es lo que hace falta en tu equipo. Lo que ya tienes sale marcado; lo que falta, con el enlace oficial para descargarlo. Según lo vayas instalando, pulsa «Comprobar otra vez».', toolsFound: 'Instalado', toolsMissing: 'Falta', toolsOptional: 'opcional', toolsGet: 'Descargar (página oficial)', toolsRefresh: 'Comprobar otra vez', toolsChecking: 'Comprobando…', toolsAllOk: 'Tienes todo lo necesario. Mira qué ordenado.', toolsSomeMissing: 'Faltan herramientas: instálalas y pulsa «Comprobar otra vez».', toolsRestart: 'Si acabas de instalar algo y sigue sin aparecer, cierra este programa y vuelve a abrirlo: algunos instaladores solo avisan a los programas que se abren después.', toolsError: 'No se pudo comprobar:', deviceTitle: 'Dónde se ejecutarán los motores', deviceIntro: 'Elige qué usar para imágenes, vídeo y música. «Automático» es lo que haría Veritmo por sí solo. A la derecha, lo que pesan los programas de cada opción para lo que has marcado.', deviceExperimental: 'experimental', deviceLocked: 'Ya hay motores instalados para este dispositivo y no se puede cambiar aquí: para usar otro, quita los motores y vuelve a añadirlos.', deviceWeight: 'programas', deviceUnknown: '+ tamaños desconocidos', deviceOnly: 'Esta máquina no tiene tarjeta gráfica: todo irá en la CPU.', deviceCards: 'Hay varias tarjetas y aquí no se elige cuál: cada programa coge la suya al ejecutarse (con una NVIDIA, la integrada no trabaja) y Veritmo no puede mandarle otra. Para dejar una fuera, no se la des a Veritmo; en Proxmox se elige al crear el contenedor o con --update-gpu.', featBackend: 'usa', programsTitle: 'Programas y librerías que se descargan', programsIntro: 'Cada uno con su peso, de dónde viene y qué se comprueba antes de instalarlo. Los modelos van aparte.', programsTotal: 'Descarga', programsNoDownload: 'Nada que descargar: los programas vienen en el paquete', programsAll: 'Programas y librerías', programsBundled: 'viene en este archivo', programsOwn: 'compilado por Veritmo', programsOther: 'programa de otro proyecto', programsFrom: 'desde', programsSha: 'SHA-256', programsSizeUnknown: 'tamaño desconocido', programsNotIncluded: 'El total no incluye', programsFor: 'para', install: 'Instalar', manageTitle: 'Ya tienes Veritmo instalado aquí', manageNewTitle: 'Ahora te cabe, y antes no', featInstalled: 'ya instalada', featNew: 'nueva para tu equipo', manageNewHint: 'Tu equipo ha cambiado desde que instalaste: estas funciones no estaban disponibles entonces y ahora sí. Pulsa «Añadir funciones» para instalarlas.', manageFolder: 'Carpeta', manageTakes: 'Ocupa', manageItems: 'Lo que hay instalado', manageFile: 'fichero', manageFiles: 'ficheros', manageAdd: 'Añadir funciones', manageUninstall: 'Desinstalar todo…', manageRemoveOne: 'Quitar', manageNewInstall: 'Instalar de nuevo', manageServerOurs: 'Hay un servidor en marcha de esta instalación: se parará antes de quitar nada.', manageServerServing: 'El servidor que te está sirviendo esta página es el de esta instalación. Si quitas algo, se apaga al final y esta página te avisará cuando esté hecho.', iconWhere: { darwin: 'en el escritorio y en Aplicaciones', windows: 'en el escritorio y en el menú Inicio', linux: 'en el escritorio y en el menú de aplicaciones' }, iconHere: 'Te he dejado el icono de Veritmo {where}. Un clic y estás dentro, que esto no es la NASA.', iconFailed: 'No he podido dejar el icono en {path}: {reason}. Veritmo sigue instalado y funcionando: ábrelo en http://127.0.0.1:4666/.', iconNone: 'Todavía no hay icono de Veritmo. Dale al botón y te lo dejo a mano.', timeTitle: 'Cuánto tardará', timeIntro: 'Depende de tu conexión, que yo no puedo saber de antemano. Como orientación, para bajar {need}:', timeRow: 'a {speed} Mbit/s', timeNote: 'Son ejemplos, no una promesa: la velocidad real la verás mientras baja. A eso súmale unos minutos de comprobar y desempaquetar, que depende de tu disco. Puedes dejarlo en segundo plano y hacer otra cosa; si se corta, retoma por donde iba.', timeBuild: 'Compilar tarda más: de unos minutos a decenas de minutos por programa, y hace falta tener instalado cmake, git y un compilador. Cada programa que compilas es uno que no te bajas.', timeH: 'h', timeM: 'min', timeLess: 'menos de 1 min', locTitle: 'Dónde instalar', locIntro: 'Veritmo es grandote: ocupa unos {need}. Dime en qué disco lo pongo, o escribe o elige la carpeta. Todo lo que instala va dentro de ella.', locIntroShared: 'Aquí solo van los programas: unos {need}. Los modelos ({models}) van aparte, a {folder}, que tiene {mfree} libres.', totalHere: 'Ocupará en la carpeta de instalación', totalModels: 'Los modelos ocuparán', totalModelsIn: 'en', locBoot: 'disco del sistema', locBrowse: 'Elegir carpeta…', locBrowsing: 'Mira la ventana que se ha abierto…', locAppended: 'Esa carpeta ya tenía cosas: lo instalo en una subcarpeta «Veritmo» para no mezclar.', locOk: 'Perfecto: ahí cabe y puedo escribir. Sin trucos.', locProblems: { empty: 'Escribe una carpeta.', relative: 'Tiene que ser una ruta completa (empieza por / o por la letra del disco), no una relativa.', root: 'No puedo instalar en la raíz del disco: elige una carpeta, por ejemplo «Veritmo».', home: 'No en tu carpeta personal a pelo: se mezclaría con todos tus ficheros. Pon una subcarpeta, por ejemplo «Veritmo».', system: 'Esa carpeta es del sistema o una de las que usas a diario (Documentos, Escritorio…). Elige otra, o una subcarpeta nueva.', 'not-a-folder': 'Eso es un fichero, no una carpeta.', 'not-writable': 'No tengo permiso para escribir ahí. Elige otra carpeta u otro disco.', 'no-space': 'No cabe: hacen falta {need} y hay {free} libres.', tight: 'Cabe, pero justo ({free} libres para {need}). Deja algo de margen o desmarca alguna función.', 'not-empty': 'Esa carpeta ya tiene cosas. Veritmo se instalaría junto a ellas y lo que ya hay se queda: ni al desinstalar «con tus datos» lo tocará, solo se borra lo que cree Veritmo. Aun así, una carpeta vacía o nueva es más limpia.', synced: 'Esa carpeta se sincroniza con la nube (iCloud, OneDrive, Dropbox…): intentaría subir decenas de GB. Mejor un sitio que no se sincronice.', 'has-install': 'Aquí ya hay un Veritmo instalado: seguirás sobre él (se añade lo que falte).' }, whereTitle: 'Dónde está cada cosa', whereApp: 'Veritmo', whereAppNote: 'Ábrelo en el navegador. Solo funciona en este equipo: la dirección es local.', whereAppNoteRemote: 'Ábrelo en el navegador, con esta misma dirección: es con la que has entrado aquí.', whereOpenAlt: 'Para abrirlo sin el icono', whereOpenPlain: 'Para abrirlo', whereFolder: 'La carpeta de la instalación', whereLog: 'El registro (si algo no arranca, ahí está el porqué)', whereNoIcon: 'No se ha podido dejar el icono. Veritmo funciona igual: ábrelo con este fichero (doble clic, o desde una terminal):', whereServer: 'Veritmo se queda trabajando en segundo plano aunque cierres esta página, sin que tengas que vigilarlo. Se para al desinstalar o al apagar el equipo.', whereRemove: 'Para quitarlo todo: vuelve a ejecutar «veritmo setup» con esta carpeta y pulsa «Desinstalar todo». Se lleva también el icono.', whereRemoveNoIcon: 'Para quitarlo todo: vuelve a ejecutar «veritmo setup» con esta carpeta y pulsa «Desinstalar todo».', finishHint: 'Falta el último paso: «Abrir Veritmo» lo arranca, te deja el icono y lo abre.', finishHintNoDesktop: 'Falta el último paso: «Abrir Veritmo» lo arranca y lo abre.', finishHintRunning: 'Veritmo ya está en marcha: ábrelo cuando quieras.', iconMake: 'Poner el icono', iconRemake: 'Rehacer el icono', iconMaking: 'Poniéndolo…', removeIcons: 'El icono de Veritmo (se va con él)', manageServerHere: 'El servidor de esta instalación está en marcha (lo arrancaste tú a mano): se parará antes de quitar nada, para que no se quede colgado de lo que se borra.',
    handOffNote: 'Esta página la sirve el servidor de esta instalación. Para quitarla se apagará: esta página esperará a que termine el que la quita y te dirá cuándo está hecho.', waitTitle: 'Quitando Veritmo…', waitText: 'El servidor se está apagando, así que esta página ya no puede hablar con él. Espero a que acabe quien lo quita; no cierres la pestaña todavía.', waitLate: 'Tarda más de lo normal. Cuando acabe, el resultado queda guardado en:', waitDone: 'Hecho', waitDoneText: 'Se quitó lo seleccionado: {n} ficheros, {size} liberados.', waitError: 'No se pudo quitar todo:', iconsLeft: 'Estos iconos no los he quitado (los has cambiado o el sistema no me ha dejado); quítalos tú:', removeServedHere: 'Esta página la sirve el propio servidor de esta instalación: quitar cosas la apagaría. Desinstala desde el panel de Veritmo, o desde la terminal: «veritmo service remove» y después «veritmo setup --uninstall».', manageServerOff: 'El servidor no está en marcha: «Arrancar y abrir» lo pone en marcha.', manageOpen: 'Abrir Veritmo', manageStartOpen: 'Arrancar y abrir Veritmo', manageOpening: 'Abriendo…', manageServerUnknown: 'Hay un servidor de Veritmo en marcha y no puedo saber si es el de esta carpeta. Páralo tú antes de quitar nada.',
    removeTitle: 'Quitar de tu equipo', removeFrees: 'Se liberarán', removeWhat: 'Se quita', removeKept: 'Se quedan, no se tocan', removeData: 'Tus datos: proyectos, base de datos, claves y los modelos que pusiste tú. No se borran, salvo que lo marques.', removeDataToo: 'Borrar también mis datos', removeDataWarn: 'Esto no se puede deshacer.', removeConfirm: 'Quitar', removeBack: 'Volver', removing: 'Quitando…', removedTitle: 'Hecho', removedText: 'Se ha quitado lo seleccionado.', manageBack: 'Volver a lo instalado', manageMoreFiles: 'y {n} ficheros más', othersTitle: 'Instalaciones en este equipo', othersHint: 'Tienes más de una. Elige cuál quieres ver o quitar.', othersHere: 'la que estás viendo', othersManage: 'Gestionar', othersRemain: 'Quedan otras instalaciones de Veritmo en este equipo.', othersSee: 'Ver las otras instalaciones', removedAll: 'Veritmo ya no está instalado en esta carpeta. Si recargas la página verás el asistente desde el principio. Lo que sea tuyo (si no marcaste borrarlo) sigue donde estaba.', removeIgnore: 'No es el de esta instalación: seguir', removeNothing: 'No hay nada que quitar.', benchOffer: 'Medir lo que hace este equipo (opcional)', benchOfferText: 'Unas pruebas pequeñas con lo que tienes instalado, para saber qué tal va este equipo. No es necesario y no se hace solo. Nadie te va a juzgar si pasas.', benchSee: 'Ver las pruebas', benchTitle: 'Medir este equipo', benchNote: 'No se envía nada a ningún sitio: el resultado se queda en la carpeta de la instalación y aquí. Usa la tarjeta gráfica y el procesador mientras dura, y el ventilador puede sonar. Puedes cancelar cuando quieras: se guarda lo que ya se midió.', benchTests: 'Pruebas', benchWould: 'Tardarían', benchNone: 'Ninguna prueba puede hacerse con lo instalado. Instala algo primero: yo no hago milagros.', benchStart: 'Ejecutar todas', benchCancel: 'Cancelar', benchBack: 'Volver', benchRunning: 'midiendo…', benchTime: 'Tiempo', benchMem: 'Memoria pico', benchBackend: 'Motor', benchWaiting: 'en cola', benchSee2: 'Ver', benchDelete: 'Borrar', benchDeleteAll: 'Borrar todo el benchmark', benchDeleteAllSure: 'Confirmar: borrar todo', benchDeleteNote: 'Borra lo que han generado las pruebas (imagen, clip y canción) y los informes guardados. No toca nada más de tu instalación.', benchRun: 'Ejecutar', benchRepeat: 'Repetir', benchRetry: 'Reintentar', benchCancelAll: 'Cancelar todo', benchMissing: 'Para exportar falta:', benchReady: 'Ya hay una de cada: puedes exportar el informe.', benchExport: 'Exportar el informe', benchEngine: 'Motor', benchCopy: 'Copiar informe', benchCopied: 'Copiado', benchDownload: 'Descargar informe', benchSend: 'Enviar este informe', benchSendNote: 'Se abre el formulario en GitHub: adjunta o pega el informe allí. La página no sube nada.', benchExportNote: 'El informe incluye las especificaciones de tu equipo (sistema, procesador, memoria, tarjetas gráficas, su nivel y qué tal va cada función) y los resultados de las pruebas, con las fases por separado. No incluye rutas, ni tu nombre de usuario, ni el nombre del equipo. Es un fichero: tú decides si lo compartes y dónde.', benchResults: 'Resultados', benchCancelled: 'Cancelado: esto es lo que se llegó a medir.', benchSaved: 'Informe guardado en', st: { ok: 'bien', skipped: 'saltada', failed: 'falló', timeout: 'se pasó de tiempo', cancelled: 'cancelada' },  filesWord: 'archivos', groupChosen: 'elegidas', groupModels: 'Modelos', groupFiles: 'Archivos', groupRest: 'Lo demás', groupDone: 'listos',
    serverOnlyTitle: 'Solo el servidor', serverOnlyText: 'Instala el programa, los motores y los modelos que marques, y deja fuera el panel de control: el servidor no lo sirve y la instalación termina en su página de gestión. Se puede añadir el panel más tarde.', serverOnlyNoDash: 'Esta versión no trae panel de control, así que se instala solo el servidor.', serverOnlyKept: 'Esta instalación ya es solo el servidor.', serverOnlyManage: 'Esta instalación es solo el servidor: no sirve ningún panel de control y se abre en su página de gestión.', serverOnlyAdd: 'Añadir el panel de control', serverOnlyAdded: 'Hecho: el servidor servirá el panel la próxima vez que arranque.', serverOnlyDone: 'Solo el servidor: no hay panel de control. El botón abre la página de gestión del servidor; la descripción de su API está en /api/openapi.json.',
    essentialTitle: 'Lo esencial', essentialsHave: 'Ya lo tienes instalado: no hay nada que descargar.', essentialText: 'Con esto Veritmo funciona: imágenes, el control de edad de lo que subes, un vídeo pequeño, música y letras.', optionalTitle: 'Opcional: puedes descargarlo más tarde', optionalText: 'Descargar todos los modelos es muy largo (muchos son de 10 a 35 GB). No hace falta ahora: la aplicación funciona con lo esencial, y el resto lo añades cuando quieras con «veritmo setup» → Gestionar → Añadir funciones.', optionalAll: 'Todo lo opcional que tu máquina soporta:', optionalChosen: 'Lo opcional que has marcado:', optionalNone: 'No has marcado nada opcional.', onlyEssential: 'Solo lo esencial', everything: 'Todo lo que mi máquina soporta', at100: 'a 100 Mbit/s', at25: 'a 25 Mbit/s',
    now: 'Ahora:', overall: 'Descargado:', itemsDone: 'elementos terminados', doing: { waiting: 'En cola', prepare: 'Preparando…', download: 'Descargando', retry: 'Se cortó la conexión: reintentando', 'copy-bundled': 'Copiando los programas que vienen en este archivo y comprobando que no están dañados (SHA-256)…', verify: 'Comprobando que el fichero está entero (SHA-256)…', unpack: 'Descomprimiendo e instalando los ficheros… (no se puede medir cuánto falta; puede tardar varios minutos)', package: 'Instalando el paquete', store: 'Copiando desde tu carpeta de modelos y comprobando el fichero…', move: 'Moviendo a su carpeta el modelo', record: 'Anotando qué ficheros instala…', done: 'Listo', skipped: 'Ya estaba instalado', failed: 'Ha fallado' },
    foldersTitle: 'Dónde guardar', whereExisting: 'Esta instalación ya tiene sus carpetas, y aquí no se tocan. Se cambian en Configuración > Datos, que copia lo que haya antes de pasarlo a la carpeta nueva.', whereInsideInstall: 'dentro de la instalación', whereGoSettings: 'Abrir Configuración > Datos', whereIntro: 'Los modelos pesan mucho y lo que generas, más. Aquí eliges en qué carpeta (y en qué disco) va cada cosa; por defecto, dentro de la instalación. Se puede cambiar después desde el panel, y la carpeta de antes nunca se borra sola.', whereModels: 'Carpeta de los modelos', whereMedia: 'Carpeta de lo que generas (proyectos, vídeos, música, imágenes)', whereMediaPlaceholder: 'Déjala vacía para guardarlo dentro de la instalación', whereHome: 'Los modelos viven aquí', whereHomeText: 'Los modelos de esta instalación se guardan en esa carpeta (y se pueden compartir con otras instalaciones). Lo que ya haya allí no se descarga otra vez.', whereRead: 'Solo usar lo que ya tengo', whereReadText: 'La carpeta solo se lee: no se escribe nada en ella.', whereFreeModels: 'Libre en el disco de los modelos', whereFreeMedia: 'Libre en el disco de lo que generas', whereSame: 'Las dos carpetas están en el mismo disco: el espacio es el de los dos juntos.', whereAccept: 'Lo entiendo, sigue', whereWarning: 'Aviso', wherePlace: 'Carpeta',
    localTitle: 'Modelos que ya tienes en este equipo (opcional)', localIntro: 'Si ya tienes modelos descargados en una carpeta, indícala: los que coincidan con los del plan no se descargan, se enlazan a la instalación (sin gastar más espacio si es el mismo disco) o se copian. Se buscan por el nombre del fichero, directamente en esa carpeta (sin subcarpetas).', localPlaceholder: 'Carpeta con tus modelos (déjala vacía si no tienes)', localClear: 'Quitar', localKeep: 'Guardar ahí también lo que se descargue', localKeepText: 'Sin marcar, esa carpeta solo se lee: no se escribe nada en ella. Marcada, se añaden los modelos nuevos que se descarguen (así no hay que bajarlos otra vez en otra instalación) y nunca se cambia un fichero tuyo.', localNote: 'Se comprueban el tamaño y la huella (SHA-256) del catálogo: un fichero que no coincida no se usa, y ese modelo se descarga.', localSaved: 'Te ahorras', localSaved2: 'de descarga.', localNothing: 'Ningún modelo de esta carpeta coincide con los del plan.', localUsed: 'Lo tiene completo: no se descarga.', localNotChosen: 'Lo tiene completo, pero no lo has elegido en esta instalación.', localIncomplete: 'Solo tiene una parte: le faltan {n} ficheros, así que se descarga entero.', localDiffers: 'un fichero tiene otro tamaño y no se usa', localChipUsed: 'se usa', localChipNot: 'no se usa', localUnknown: 'Ficheros que parecen modelos y no reconozco por el nombre ({n})', localErrors: { 'not-found': 'Esa carpeta no existe.', 'not-a-folder': 'Eso no es una carpeta.', unreadable: 'No puedo leer esa carpeta.', 'inside-install': 'Esa carpeta es la de la instalación o está dentro de ella: elige otra, fuera de ella.', relative: 'Escribe la ruta completa de la carpeta.' },
    installing: 'Instalando…', jobRunning: 'Hay una instalación en curso', jobSee: 'Ver progreso', jobCancel: 'Cancelar instalación', jobSure: 'Se para ahora. Lo que ya se descargó se queda y una nueva instalación sigue por donde iba.', jobYes: 'Sí, cancelar', jobKeep: 'Seguir instalando', jobCancelling: 'Cancelando…', elsewhere: 'Otro veritmo setup lo está instalando. En una terminal: «veritmo setup» abre su página y «veritmo setup --cancel» lo cancela.', jobCancelled: 'Instalación cancelada', jobCancelledText: 'Lo que ya se descargó se queda: al instalar otra vez continúa por donde iba.', left: 'Quedan', toDownload: 'por descargar', about: 'unos', atSpeed: 'a', underMin: 'menos de 1 min', orMore: 'o más (hay descargas de tamaño desconocido)', measuring: 'midiendo la velocidad…', open: 'Abrir Veritmo', retry: 'Reintentar',
    done: 'Instalado. Ahora, a lo bueno.', doneWithProblems: 'Instalado, pero algo no arranca', startProblem: '%PROGRAM% está instalado, pero no arranca.', startLacks: 'Le falta:', startPackage: 'Lo trae el paquete', startCommand: 'Para instalarlo:', startNoReinstall: 'Instalarlo otra vez no lo arregla.', failed: 'Ha fallado', waiting: 'en espera', skipped: 'ya estaba', phase: { download: 'descargando', verify: 'comprobando', unpack: 'desempaquetando', done: 'listo', failed: 'fallo', skipped: 'omitido', waiting: 'en espera' },
    opening: 'Arrancando el servidor…', opened: 'Veritmo está en marcha y se ha abierto en el navegador. A currar.',
  },
  en: {
    fitReady: 'ready', fitTight: 'tight', fitUnfit: 'does not fit', fitUnknown: 'we do not know', modelsSummaryMore: 'See which', fitNeedsProgram: 'program missing', fitIncomplete: 'incomplete', commercialYes: 'commercial use: yes', commercialNo: 'commercial use: no', commercialConditions: 'commercial use: with conditions', commercialUnknown: 'commercial use: unconfirmed',
    featModelsMissingProgram: 'Models already downloaded (%MODELS%), the program is missing: %LEFT% left to download.', featModelsMissingProgramNoSize: 'Models already downloaded (%MODELS%), the program is missing.', nothingToGet: 'nothing to download: you have it all.', nothingChosen: 'nothing is chosen.', sizeNotKnown: 'its size is not known yet.', programsInstalled: 'already installed', featModelsThere: 'Models already downloaded in your folder (%MODELS%).',
    foundTitle: 'Already in your folder of models', foundLoading: 'Looking at your folder of models…', foundFolder: 'Folder', foundIncomplete: 'incomplete', foundIncompleteWhy: 'Some files are missing or one weighs something other than the catalog says: it does not count as installed.', foundOthers: 'and %N% more files that belong to no model of the catalog (%SIZE%)', foundPartial: 'The folder took too long or is huge: this is what could be seen.', foundUnavailable: 'The folder of models is not answering right now. When it is back, this list will show up here.',
    title: 'Veritmo setup', step: ['Your machine', 'How', 'What', 'Install'],
    inContainer: 'In a container', folders: 'Where the models and the results go', folderModels: 'Models', folderResults: 'Results', folderNetwork: 'network folder', folderLocal: 'disk', folderWritable: 'writable', folderPresent: 'models already there, not downloaded', folderNoBackup: 'A backup of the container does not include these folders.',
    machine: 'Your machine', system: 'System', cpu: 'Processor', ram: 'Memory', gpu: 'Graphics card', noGpu: 'No graphics card',
    driver: 'driver', disk: 'Free disk', freeAt: 'at', features: 'See it feature by feature', verdict: { yes: 'runs well', tight: 'tight', no: 'does not fit',
      experimental: 'experimental', 'yes-slow': 'fits, slower', 'tight-slow': 'tight, slower', 'cpu-slow': 'slow on CPU', 'cpu-impractical': 'hours on CPU', 'not-measured': 'not measured' },
    cont: 'Continue', back: 'Back', close: 'Close', exit: 'Exit', closing: 'Closing…', closedTab: 'You can close this tab now.', closedAfter: 'Done. The setup has ended.', closedStopped: 'Install stopped. What was downloaded stays: installing again goes on from where it was.', closedRemoved: 'Install stopped and undone: what it added this time is gone. What you already had and your data stay where they were.', closedStay: 'This page belongs to the Veritmo server, which keeps running: only the tab closes.', cdTitle: 'Stop the install', cdText: 'It stops now and the setup closes. What should I do with what is already on your computer?', cdKeep: 'Stop and keep what was downloaded', cdKeepHint: 'What was already downloaded stays: installing again goes on from where it was.', cdRemove: 'Stop and remove what this install added', cdRemoveHint: 'Only what was added this time is deleted. What was installed before and your data are not touched.', cdBack: 'Keep installing', exitFailed: 'Could not close:', closed: 'Closed. Nothing was installed: not a single byte, scout\'s honour.', openedClosed: 'Veritmo opens in this very tab and keeps running on its own. This setup has closed itself (you can close the terminal). To manage the install, run the tests or uninstall, run "veritmo setup" again.', nothing: 'Nothing is downloaded or written until you confirm the install.',
    noRelease: 'This version has no components release yet: you can look at your machine and the plan, but not install.',
    how: 'How to install it', native: 'Native install', nativeD: 'Veritmo and its programs in a folder on your machine. Recommended.',
    docker: 'Docker', dockerD: 'Everything in containers with Docker Compose.', dockerNo: 'Docker does not answer: if you have it, start its engine (OrbStack, Docker Desktop) and reload the page. On Linux with an NVIDIA card its runtime is needed too.', dockerMac: 'On a Mac, Docker cannot use the Apple GPU: everything would run on the CPU only and the music and 3D services would not start. Use the native install, which does use Metal.',
    binaries: 'Ready-made programs', binariesD: 'Downloaded and checked against their SHA-256.', binariesWin: ' They are unsigned: Windows (SmartScreen) will warn.', binariesMac: ' They are unsigned: macOS (Gatekeeper) will warn. On macOS 15 or later: System Settings › Privacy & Security › Open Anyway.',
    build: 'Build them myself', buildD: 'No program is downloaded: the page shows the commands and builds nothing.',
    what: 'What to install', folder: 'Install folder', total: 'It takes', of: 'of', free: 'free', unknownSize: 'size not known for',
    licences: 'Licences with conditions', accept: 'I accept', acceptTyped: 'To install "%NAME%", type "%ID%" as the explicit acceptance of its licence%PARTS%.', acceptParts: ', its acceptable-use policy and the territory conditions above',
    loadMachine: 'Looking at your machine…', loadPlan: ['Looking at your card…', 'Working out what fits…', 'Checking the disk…', 'Almost there…'], loadManage: 'Reading what is installed…',
    commands: 'Commands to build', toolsTitle: 'What you need to have to build', toolsIntro: 'This is what your machine needs. What you already have is checked; what is missing comes with the official link to download it. As you install things, press "Check again".', toolsFound: 'Installed', toolsMissing: 'Missing', toolsOptional: 'optional', toolsGet: 'Download (official page)', toolsRefresh: 'Check again', toolsChecking: 'Checking…', toolsAllOk: 'You have everything that is needed. Look how tidy.', toolsSomeMissing: 'Some tools are missing: install them and press "Check again".', toolsRestart: 'If you just installed something and it still does not show up, close this program and open it again: some installers only tell the programs that start afterwards.', toolsError: 'Could not check:', deviceTitle: 'Where the engines will run', deviceIntro: 'Choose what to use for pictures, video and music. "Automatic" is what Veritmo would do by itself. On the right, what the programs of each option weigh for what you ticked.', deviceExperimental: 'experimental', deviceLocked: 'Engines are already installed for this device and it cannot be changed here: to use another one, remove the engines and add them again.', deviceWeight: 'programs', deviceUnknown: '+ sizes not known', deviceOnly: 'This machine has no graphic card: everything will run on the CPU.', deviceCards: 'There are several cards and none can be picked here: each program takes its own when it runs (with an NVIDIA card, the integrated one does no work) and Veritmo cannot send it to another. To leave one out, do not give it to Veritmo; on Proxmox that is chosen when the container is made, or with --update-gpu.', featBackend: 'uses', programsTitle: 'Programs and libraries that are downloaded', programsIntro: 'Each with its weight, where it comes from and what is checked before it is installed. The models are apart.', programsTotal: 'Download', programsNoDownload: 'Nothing to download: the programs come in the package', programsAll: 'Programs and libraries', programsBundled: 'comes with this archive', programsOwn: 'built by Veritmo', programsOther: "another project's program", programsFrom: 'from', programsSha: 'SHA-256', programsSizeUnknown: 'size not known', programsNotIncluded: 'The total does not include', programsFor: 'for', install: 'Install', manageTitle: 'You already have Veritmo installed here', manageNewTitle: 'Now fits, and did not before', featInstalled: 'installed', featNew: 'new for your machine', manageNewHint: 'Your machine has changed since you installed: these features were not available then and are now. Press "Add features" to install them.', manageFolder: 'Folder', manageTakes: 'Takes', manageItems: 'What is installed', manageFile: 'file', manageFiles: 'files', manageAdd: 'Add features', manageUninstall: 'Uninstall everything…', manageRemoveOne: 'Remove', manageNewInstall: 'Install again', manageServerOurs: 'A server of this install is running: it is stopped before anything is removed.', manageServerServing: 'The server that is serving you this page is the one of this install. If you remove something it stops at the end, and this page tells you when it is done.', iconWhere: { darwin: 'on the desktop and in Applications', windows: 'on the desktop and in the Start menu', linux: 'on the desktop and in the applications menu' }, iconHere: 'I left the Veritmo icon {where}. One click and you are in, this is not rocket science.', iconFailed: 'I could not leave the icon in {path}: {reason}. Veritmo is still installed and working: open it at http://127.0.0.1:4666/.', iconNone: 'There is no Veritmo icon yet. Press the button and I will leave it handy.', timeTitle: 'How long it will take', timeIntro: 'It depends on your connection, which I cannot know beforehand. As a guide, to download {need}:', timeRow: 'at {speed} Mbit/s', timeNote: 'These are examples, not a promise: you will see the real speed while it downloads. Add a few minutes for checking and unpacking, which depends on your disk. You can leave it in the background and do something else; if it is cut, it picks up where it was.', timeBuild: 'Building takes longer: from a few minutes to tens of minutes per program, and you need cmake, git and a compiler installed. Every program you build is one you do not download.', timeH: 'h', timeM: 'min', timeLess: 'under 1 min', locTitle: 'Where to install', locIntro: 'Veritmo is a big one: about {need}. Tell me which disk to put it on, or write or pick the folder. Everything it installs goes inside it.', locIntroShared: 'Only the programs go here: about {need}. The models ({models}) go elsewhere, to {folder}, which has {mfree} free.', totalHere: 'It takes in the install folder', totalModels: 'The models will take', totalModelsIn: 'in', locBoot: 'system disk', locBrowse: 'Pick a folder…', locBrowsing: 'Look for the window that just opened…', locAppended: 'That folder already had things: I install in a “Veritmo” subfolder so as not to mix them.', locOk: 'Perfect: it fits there and I can write. No tricks.', locProblems: { empty: 'Write a folder.', relative: 'It has to be a full path (it starts with / or the drive letter), not a relative one.', root: 'I cannot install at the root of a disk: pick a folder, for instance “Veritmo”.', home: 'Not in your home folder itself: it would mix with all your files. Use a subfolder, for instance “Veritmo”.', system: 'That folder belongs to the system or is one you use every day (Documents, Desktop…). Pick another one, or a new subfolder.', 'not-a-folder': 'That is a file, not a folder.', 'not-writable': 'I am not allowed to write there. Pick another folder or disk.', 'no-space': 'It does not fit: {need} needed and {free} free.', tight: 'It fits, but only just ({free} free for {need}). Leave some room or untick a feature.', 'not-empty': 'That folder already has things. Veritmo would be installed beside them and what is there stays: not even uninstalling “with your data” touches it, only what Veritmo creates is deleted. Still, a new or empty folder is tidier.', synced: 'That folder is synced with the cloud (iCloud, OneDrive, Dropbox…): it would try to upload tens of GB. Better a place that is not synced.', 'has-install': 'There is a Veritmo installed here already: you go on top of it (what is missing is added).' }, whereTitle: 'Where everything is', whereApp: 'Veritmo', whereAppNote: 'Open it in the browser. It only works on this machine: the address is local.', whereAppNoteRemote: 'Open it in the browser, with this same address: it is the one you came in with.', whereOpenAlt: 'To open it without the icon', whereOpenPlain: 'To open it', whereFolder: 'The install folder', whereLog: 'The log (if something does not start, the reason is there)', whereNoIcon: 'The icon could not be left. Veritmo works all the same: open it with this file (double click, or from a terminal):', whereServer: 'Veritmo keeps working in the background even if you close this page, with nothing for you to watch. It stops when you uninstall it or switch the machine off.', whereRemove: 'To remove everything: run “veritmo setup” again on this folder and press “Uninstall all”. The icon goes with it.', whereRemoveNoIcon: 'To remove everything: run “veritmo setup” again on this folder and press “Uninstall all”.', finishHint: 'One step is left: “Open Veritmo” starts it, leaves the icon and opens it.', finishHintNoDesktop: 'One step is left: “Open Veritmo” starts it and opens it.', finishHintRunning: 'Veritmo is already running: open it whenever you like.', iconMake: 'Make the icon', iconRemake: 'Make the icon again', iconMaking: 'Making it…', removeIcons: 'The Veritmo icon (it goes with it)', manageServerHere: 'The server of this install is running (you started it by hand): it is stopped before anything is removed, so that it is not left hanging from what is deleted.',
    handOffNote: 'This page is served by the server of this install. To remove it, the server will stop: this page waits for what removes it to finish and tells you when it is done.', waitTitle: 'Removing Veritmo…', waitText: 'The server is stopping, so this page can no longer talk to it. I am waiting for what removes it to finish; do not close the tab yet.', waitLate: 'It is taking longer than usual. When it ends, the result is saved in:', waitDone: 'Done', waitDoneText: 'What you selected was removed: {n} files, {size} freed.', waitError: 'Not everything could be removed:', iconsLeft: 'I did not remove these icons (you changed them, or the system would not let me); remove them yourself:', removeServedHere: 'This page is served by the server of this install, and removing things would switch it off. Uninstall from the Veritmo dashboard, or from the terminal: “veritmo service remove”, then “veritmo setup --uninstall”.', manageServerOff: 'The server is not running: “Start and open” brings it up.', manageOpen: 'Open Veritmo', manageStartOpen: 'Start and open Veritmo', manageOpening: 'Opening…', manageServerUnknown: 'A Veritmo server is running and I cannot tell whether it is the one of this folder. Stop it yourself before removing anything.',
    removeTitle: 'Remove from your computer', removeFrees: 'It frees', removeWhat: 'It removes', removeKept: 'It keeps, untouched', removeData: 'Your data: projects, database, keys and the models you put there yourself. Not deleted unless you tick it.', removeDataToo: 'Also delete my data', removeDataWarn: 'This cannot be undone.', removeConfirm: 'Remove', removeBack: 'Back', removing: 'Removing…', removedTitle: 'Done', removedText: 'What you selected was removed.', manageBack: 'Back to what is installed', manageMoreFiles: 'and {n} more files', othersTitle: 'Installs on this computer', othersHint: 'You have more than one. Pick the one you want to see or remove.', othersHere: 'the one you are looking at', othersManage: 'Manage', othersRemain: 'There are other Veritmo installs on this computer.', othersSee: 'See the other installs', removedAll: 'Veritmo is no longer installed in this folder. If you reload the page you will see the wizard from the start. Whatever is yours (if you did not tick deleting it) stays where it was.', removeIgnore: 'It is not the one of this install: go on', removeNothing: 'There is nothing to remove.', benchOffer: 'Measure what this machine does (optional)', benchOfferText: 'A few small tests with what you have installed, to see how well this machine does. It is not needed and it does not start by itself. Nobody will judge you if you skip it.', benchSee: 'See the tests', benchTitle: 'Measure this machine', benchNote: 'Nothing is sent anywhere: the result stays in the install folder and here. It uses the graphics card and the processor while it lasts, and the fan may spin. You can cancel at any time: what was already measured is kept.', benchTests: 'Tests', benchWould: 'They would take', benchNone: 'No test can be made with what is installed. Install something first: I do not do miracles.', benchStart: 'Run all', benchCancel: 'Cancel', benchBack: 'Back', benchRunning: 'measuring…', benchTime: 'Time', benchMem: 'Peak memory', benchBackend: 'Engine', benchWaiting: 'queued', benchSee2: 'View', benchDelete: 'Delete', benchDeleteAll: 'Delete the whole benchmark', benchDeleteAllSure: 'Confirm: delete everything', benchDeleteNote: 'It deletes what the tests made (picture, clip and song) and the saved reports. It touches nothing else of your install.', benchRun: 'Run', benchRepeat: 'Repeat', benchRetry: 'Retry', benchCancelAll: 'Cancel all', benchMissing: 'To export it is missing:', benchReady: 'There is one of each: you can export the report.', benchExport: 'Export the report', benchEngine: 'Engine', benchCopy: 'Copy report', benchCopied: 'Copied', benchDownload: 'Download report', benchSend: 'Send this report', benchSendNote: 'The form opens on GitHub: attach or paste the report there. This page uploads nothing.', benchExportNote: 'The report holds the specifications of your machine (system, processor, memory, graphics cards, its tier and how well each feature does) and the results of the tests, with the phases apart. It holds no paths, no user name and no machine name. It is a file: you decide whether to share it and where.', benchResults: 'Results', benchCancelled: 'Cancelled: this is what got measured.', benchSaved: 'Report saved in', st: { ok: 'ok', skipped: 'skipped', failed: 'failed', timeout: 'went over its time', cancelled: 'cancelled' },  filesWord: 'files', groupChosen: 'chosen', groupModels: 'Models', groupFiles: 'Files', groupRest: 'Everything else', groupDone: 'done',
    serverOnlyTitle: 'Server only', serverOnlyText: 'Installs the program, the engines and the models you tick, and leaves the dashboard out: the server does not serve it and the install ends on its management page. You can add the dashboard later.', serverOnlyNoDash: 'This release carries no dashboard, so only the server is installed.', serverOnlyKept: 'This install is already the server only.', serverOnlyManage: 'This install is the server only: it serves no dashboard and opens on its management page.', serverOnlyAdd: 'Add the dashboard', serverOnlyAdded: 'Done: the server will serve the dashboard the next time it starts.', serverOnlyDone: 'Server only: there is no dashboard. The button opens the management page of the server; the description of its API is at /api/openapi.json.',
    essentialTitle: 'The essentials', essentialsHave: 'It is already installed: nothing to download.', essentialText: 'With this Veritmo works: pictures, the age check of what you upload, a small video, music and lyrics.', optionalTitle: 'Optional: you can download it later', optionalText: 'Downloading every model takes very long (many are 10 to 35 GB). It is not needed now: the app works with the essentials, and you add the rest whenever you like with "veritmo setup" → Manage → Add features.', optionalAll: 'All the optional your machine supports:', optionalChosen: 'The optional you ticked:', optionalNone: 'You have not ticked anything optional.', onlyEssential: 'Only the essentials', everything: 'Everything my machine supports', at100: 'at 100 Mbit/s', at25: 'at 25 Mbit/s',
    now: 'Now:', overall: 'Downloaded:', itemsDone: 'items finished', doing: { waiting: 'Queued', prepare: 'Getting ready…', download: 'Downloading', retry: 'The connection dropped: trying again', 'copy-bundled': 'Copying the programs that come in this archive and checking they are not damaged (SHA-256)…', verify: 'Checking the file is whole (SHA-256)…', unpack: 'Unpacking and installing the files… (how much is left cannot be measured; it can take several minutes)', package: 'Installing the package', store: 'Copying from your folder of models and checking the file…', move: 'Moving to its folder the model', record: 'Writing down which files it installs…', done: 'Done', skipped: 'Already installed', failed: 'It failed' },
    foldersTitle: 'Where to keep things', whereExisting: 'This install already has its folders, and they are not touched here. They are changed in Settings > Data, which copies what they hold before moving it to the new folder.', whereInsideInstall: 'inside the install', whereGoSettings: 'Open Settings > Data', whereIntro: 'Models are big and what you make is bigger. Here you choose which folder (and which disk) holds each thing; by default, inside the install. It can be changed later from the panel, and the old folder is never deleted by itself.', whereModels: 'Folder of the models', whereMedia: 'Folder of what you make (projects, videos, music, pictures)', whereMediaPlaceholder: 'Leave it empty to keep it inside the install', whereHome: 'The models live here', whereHomeText: 'The models of this install are kept in that folder (and can be shared with other installs). What is already there is not downloaded again.', whereRead: 'Only use what I already have', whereReadText: 'The folder is only read: nothing is written in it.', whereFreeModels: 'Free on the disk of the models', whereFreeMedia: 'Free on the disk of what you make', whereSame: 'The two folders are on the same disk: the room is that of both together.', whereAccept: 'I understand, go on', whereWarning: 'Warning', wherePlace: 'Folder',
    localTitle: 'Models you already have on this machine (optional)', localIntro: 'If you already have models downloaded in a folder, point to it: the ones that match the plan are not downloaded, they are linked into the install (no extra space on the same disk) or copied. They are found by file name, directly in that folder (no subfolders).', localPlaceholder: 'Folder with your models (leave it empty if you have none)', localClear: 'Remove', localKeep: 'Also keep there what is downloaded', localKeepText: 'Unticked, that folder is only read: nothing is written in it. Ticked, the new models that are downloaded are added to it (so they are not downloaded again in another install) and a file of yours is never changed.', localNote: 'The size and the SHA-256 of the catalog are checked: a file that does not match is not used, and that model is downloaded.', localSaved: 'You save', localSaved2: 'of download.', localNothing: 'No model in this folder matches the plan.', localUsed: 'It has it whole: it is not downloaded.', localNotChosen: 'It has it whole, but you did not choose it in this install.', localIncomplete: 'It has only a part: {n} files are missing, so it is downloaded whole.', localDiffers: 'a file has another size and is not used', localChipUsed: 'used', localChipNot: 'not used', localUnknown: 'Files that look like models and I do not recognise by name ({n})', localErrors: { 'not-found': 'That folder does not exist.', 'not-a-folder': 'That is not a folder.', unreadable: 'I cannot read that folder.', 'inside-install': 'That folder is the install folder or inside it: choose another one, outside it.', relative: 'Write the full path of the folder.' },
    installing: 'Installing…', jobRunning: 'An install is running', jobSee: 'See progress', jobCancel: 'Cancel install', jobSure: 'It stops now. What was already downloaded stays and a new install goes on from where it was.', jobYes: 'Yes, cancel', jobKeep: 'Keep installing', jobCancelling: 'Cancelling…', elsewhere: 'Another veritmo setup is installing it. In a terminal: "veritmo setup" opens its page and "veritmo setup --cancel" cancels it.', jobCancelled: 'Install cancelled', jobCancelledText: 'What was already downloaded stays: installing again goes on from where it was.', left: 'Left', toDownload: 'to download', about: 'about', atSpeed: 'at', underMin: 'under 1 min', orMore: 'or more (some downloads have no known size)', measuring: 'measuring the speed…', open: 'Open Veritmo', retry: 'Retry',
    done: 'Installed. Now for the good part.', doneWithProblems: 'Installed, but something does not start', startProblem: '%PROGRAM% is installed, but it does not start.', startLacks: 'It lacks:', startPackage: 'The package that brings it is', startCommand: 'To install it:', startNoReinstall: 'Installing it again does not fix it.', failed: 'It failed', waiting: 'waiting', skipped: 'already there', phase: { download: 'downloading', verify: 'checking', unpack: 'unpacking', done: 'done', failed: 'failed', skipped: 'skipped', waiting: 'waiting' },
    opening: 'Starting the server…', opened: 'Veritmo is running and it opened in your browser. Time to work.',
  },
};

// where a machine report goes: the same address as capability.MachineReportURL (a test keeps them equal)
const MACHINE_REPORT_URL = 'https://github.com/privadosIA/veritmo/issues/new?template=machine-report.yml';
const S = { lang: 'en', machine: null, step: 1, plan: null, polled: null,
  choices: { mode: 'native', build: false, server_only: false, dir: '', features: [], accepted: [], device: 'auto', backend: '', models_dir: '', models_dir_keep: false, models_dir_use: 'read', media_dir: '', folders_accept: [] }, deviceId: 'auto', featuresSeeded: false, typed: {} };
const $ = (sel) => document.querySelector(sel);
const t = () => T[S.lang];
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const tx = (o) => (o && (o[S.lang] || o.en || o.es)) || '';
const gb = (b) => (b >= 2 ** 30 ? (b / 2 ** 30).toFixed(1) + ' GB' : Math.round(b / 2 ** 20) + ' MB');

// the server leaves out the lists that are empty: the page works with every list present
function normalise(plan) {
  for (const k of ['features', 'items', 'licences', 'commands', 'local_builds', 'unknown_sizes', 'warnings', 'blockers', 'device_weights', 'program_unknown']) plan[k] = plan[k] || [];
  return plan;
}

// The token of the page: it comes in the address the page was opened with (?t=) and is kept for the session. Served by `veritmo setup` the cookie that goes
// with it is enough; served by `veritmo serve` (at /setup/) the server asks for its access token on every call, and this is what carries it.
const TOKEN = (() => {
  let t = new URLSearchParams(location.search).get('t') || '';
  try { if (t) sessionStorage.setItem('veritmo_setup_token', t); else t = sessionStorage.getItem('veritmo_setup_token') || ''; } catch (e) { /* no storage: the cookie or the address do */ }
  return t;
})();
// The app served by this same server asks for the same token, and it keeps its connection in the storage of this address, which this page shares: opened with the
// token (?t=), the page leaves it saved for the app, so opening the app afterwards does not ask for a connection. A connection to another server that the person
// saved is left alone. With go=app it then goes to the app.
(() => {
  const q = new URLSearchParams(location.search);
  const t = q.get('t');
  if (!t) return;
  try {
    const raw = localStorage.getItem('lab.connection');
    const saved = raw ? JSON.parse(raw) : null;
    if (!saved || !saved.server) localStorage.setItem('lab.connection', JSON.stringify({ server: '', token: t }));
  } catch (e) { /* no storage: the app will ask */ }
  if (q.get('go') === 'app') location.replace('/');
})();
// Once the page has the key it does not keep it in the address bar, where it would end up in the history and in any screenshot: it stays in the session of this tab
// (above) and in the cookie the server set when the page was opened with it. A reload takes it from there; the rest of the query (the language) stays.
(() => {
  const q = new URLSearchParams(location.search);
  if (!q.has('t')) return;
  q.delete('t');
  const rest = q.toString();
  try { history.replaceState(history.state, '', location.pathname + (rest ? '?' + rest : '') + location.hash); } catch (e) { /* the address stays as it was */ }
})();
const withToken = (url) => (TOKEN ? url + (url.includes('?') ? '&' : '?') + 't=' + encodeURIComponent(TOKEN) : url);

// ---- inside the desktop app (veritmo-desktop) -----------------------------------------------------------------------------------------------------------
// The app loads this page in its own window with ?desktop=1 and answers three requests that a web page cannot do on its own: the system's dialog to pick a
// folder, opening a link in the system browser, and the system's dialog to save a file. The page posts one JSON message to the window's host and the app answers
// by calling veritmoDesktopReply. Outside the app none of this exists and the page does what it always did.
// inApp is asked when it matters, not once at load: the host of the app is in the window before any page runs, but nothing here depends on that order
const desktopAsked = (() => {
  let on = new URLSearchParams(location.search).get('desktop') === '1';
  try { if (on) sessionStorage.setItem('veritmo_setup_desktop', '1'); else on = sessionStorage.getItem('veritmo_setup_desktop') === '1'; } catch (e) { /* no storage: the address says it */ }
  return on;
})();
function inApp() {
  const w = window;
  return desktopAsked && !!((w.webkit && w.webkit.messageHandlers && w.webkit.messageHandlers.external) || (w.chrome && w.chrome.webview));
}
const desktopWaiting = new Map();
let desktopSeq = 0;
window.veritmoDesktopReply = (id, result) => { const done = desktopWaiting.get(id); if (done) { desktopWaiting.delete(id); done(result); } };
function desktopCall(cmd, args) {
  return new Promise((resolve) => {
    const id = ++desktopSeq;
    desktopWaiting.set(id, resolve);
    const msg = JSON.stringify(Object.assign({ v: 1, id, cmd }, args));
    const w = window;
    if (w.webkit && w.webkit.messageHandlers && w.webkit.messageHandlers.external) w.webkit.messageHandlers.external.postMessage(msg);
    else w.chrome.webview.postMessage(msg);
    setTimeout(() => { if (desktopWaiting.delete(id)) resolve({ error: 'the app did not answer' }); }, 10 * 60 * 1000);
  });
}
// links to other sites, and anything that wants a new window, go to the system browser: the window of the app only ever shows this program
{
  const outside = (href) => { try { return new URL(href, location.href).href; } catch (e) { return ''; } };
  document.addEventListener('click', (e) => {
    if (!inApp()) return;
    const a = e.target.closest && e.target.closest('a[href]');
    if (!a) return;
    const to = outside(a.getAttribute('href'));
    if (to && (a.target === '_blank' || new URL(to).origin !== location.origin)) { e.preventDefault(); desktopCall('openExternal', { url: to }); }
  }, true);
  const plainOpen = window.open.bind(window);
  window.open = (u, ...rest) => { if (!inApp()) return plainOpen(u, ...rest); const to = u ? outside(String(u)) : ''; if (to) desktopCall('openExternal', { url: to }); return null; };
}
// pickFolder shows the dialog to choose a folder (the app's own inside the app, the system's through the server outside it) and gives what api('browse') gives
async function pickFolder(start, raw) {
  if (!inApp()) return api('browse', { start, raw });
  const r = await desktopCall('pickFolder', { start });
  if (r.error) throw new Error(r.error);
  if (r.cancelled || !r.path) return { cancelled: true };
  return api('browse', { picked: r.path, raw });
}

async function api(path, body) {
  const headers = body === undefined ? {} : { 'Content-Type': 'application/json' };
  if (TOKEN) headers['X-Setup-Token'] = TOKEN;
  const opt = body === undefined ? { headers } : { method: 'POST', headers, body: JSON.stringify(body) };
  const r = await fetch('/setup/api/' + path, opt);
  const data = await r.json().catch(() => ({}));
  if (!r.ok && !data.plan) { const e = new Error(data.error || r.statusText); e.code = data.code; e.data = data; throw e; }
  return data;
}

// The screen that stands in while something is asked: the blocks of what is coming drawn and breathing, and a line that says what is being done (and
// changes, so a slow step does not look stuck). `what` is a text or a list of them; with "reduce motion" the blocks are still and the line is the only thing that moves.
let loadingTimer = null;
function loadingScreen(id, what, blocks) {
  clearInterval(loadingTimer);
  const list = Array.isArray(what) ? what : [what];
  const bone = (w, h) => `<span class="bone" style="width:${w};height:${h}"></span>`;
  const panel = (n) => `<div class="panel skeleton" aria-hidden="true">${bone('38%', '16px')}${Array.from({ length: n }, (_, i) => bone(['92%', '78%', '85%', '64%'][i % 4], '12px')).join('')}</div>`;
  shell(`<section id="${id}" aria-busy="true"><div class="panel loading"><p class="loading-line" id="loading-status" role="status"><span class="dots" aria-hidden="true"></span>${esc(list[0])}</p></div>
    ${Array.from({ length: blocks || 3 }, (_, i) => panel(i === 0 ? 3 : 4)).join('')}</section>`, { bare: id === 'screen-loading' });
  if (list.length > 1) {
    let i = 0;
    loadingTimer = setInterval(() => { i = Math.min(i + 1, list.length - 1); const el = $('#loading-status'); if (!el) { clearInterval(loadingTimer); return; } el.lastChild.textContent = list[i]; }, 2500);
  }
}
function stopLoading() { clearInterval(loadingTimer); loadingTimer = null; }

function shell(inner, opts) {
  const bare = !!(opts && opts.bare);
  const st = bare ? '' : t().step.map((_, i) => `<li class="${i < S.step ? 'on' : ''}"></li>`).join('');
  $('#app').innerHTML = `
    <div class="top"><span class="brand">Veritmo</span>
      ${opts && opts.noExit ? '' : `<button type="button" class="exit" id="btn-exit">${esc(t().exit)}</button>`}
      <span class="lang" role="group" aria-label="language">
        <button type="button" data-lang="es" aria-pressed="${S.lang === 'es'}">ES</button>
        <button type="button" data-lang="en" aria-pressed="${S.lang === 'en'}">EN</button></span></div>
    ${bare ? '' : `<ol class="steps" aria-label="${esc(t().step[S.step - 1])}">${st}</ol>`}
    ${inner}`;
  const exitBtn = $('#btn-exit'); if (exitBtn) exitBtn.addEventListener('click', exitSetup);
  document.querySelectorAll('[data-lang]').forEach((b) => b.addEventListener('click', () => { S.lang = b.dataset.lang; document.documentElement.lang = S.lang; render(); }));
}

function gpuLines(m) {
  if (!m.gpus || !m.gpus.length) return `<dd>${esc(t().noGpu)}</dd>`;
  return m.gpus.map((g) => `<dd>${esc(g.name)}${g.vram_mb ? ' · ' + gb(g.vram_mb * 2 ** 20) : ''}${g.driver_version ? ` · ${esc(t().driver)} ${esc(g.driver_version)}` : ''}${g.unified_memory ? ' (unified)' : ''}</dd>`).join('');
}

function machineScreen() {
  const a = S.machine, r = a.report, m = r.machine, tier = r.tier;
  // one fold per group (images, video, music…), closed: with how many of its functions go well, so that it says something before it is opened
  const verdicts = r.areas.map((ar) => `<details class="fold area" data-group="area:${esc(ar.id)}" ${groupOpen('area:' + ar.id, false) ? 'open' : ''}>
    <summary><strong>${esc(tx(ar.title))}</strong> <span class="meta">${ar.verdicts.filter((v) => v.verdict === 'yes').length}/${ar.verdicts.length} ${esc(t().verdict.yes)}</span></summary>
    ${ar.verdicts.map((v) => `
      <div class="row"><div class="grow"><strong>${esc(tx(v.title))}</strong><div class="meta">${esc(tx(v.reason))}</div></div>
      <span class="chip ${esc(v.verdict)}">${esc(t().verdict[v.verdict] || v.verdict)}</span></div>`).join('')}</details>`).join('');
  const folders = (a.folders || []).map((f) => `<div class="row"><div class="grow"><strong>${esc(f.role === 'models' ? t().folderModels : t().folderResults)}</strong> <span class="mono">${esc(f.dir)}</span>
      <div class="meta">${f.problem ? esc(f.problem) : `${esc(f.network ? t().folderNetwork : t().folderLocal)} · ${esc(t().folderWritable)} · ${gb(f.free_bytes || 0)} ${esc(t().disk.toLowerCase())}`}${(f.models || []).length ? ` · ${f.models.length} ${esc(t().folderPresent)}` : ''}</div></div>
      <span class="chip ${f.problem ? 'no' : 'yes'}">${f.problem ? '✕' : '✓'}</span></div>`).join('');
  shell(`
    <section id="screen-machine">
      <div class="panel">
        <div class="meta">${esc(t().machine)}</div>
        <div class="hero" id="tier-name">${esc(tx(tier.name))}</div>
        <p id="tier-headline">${esc(tx(tier.headline))}</p>
        <p class="can" id="tier-can">${esc(tx(tier.can))}</p>
        <p class="cannot dim" id="tier-cannot">${esc(tx(tier.cannot))}</p>
        ${tier.slow ? `<p class="dim" id="tier-slow">${esc(tx(tier.slow))}</p>` : ''}
        ${tier.experimental ? `<div class="invite" id="tier-invite">${esc(tx(tier.invite))}</div>` : ''}
        ${r.cpu_note ? `<p class="meta" style="margin-top:12px">${esc(tx(r.cpu_note))}</p>` : ''}
      </div>
      <div class="panel"><dl class="facts">
        <dt>${esc(t().system)}</dt><dd>${esc(m.os)} ${esc(m.arch)}${a.container ? ` · ${esc(t().inContainer)} (${esc(a.container)})` : ''}</dd>
        <dt>${esc(t().cpu)}</dt><dd>${esc(m.cpu_model || '—')} · ${m.cores} threads</dd>
        <dt>${esc(t().ram)}</dt><dd>${gb(m.ram_mb * 2 ** 20)}</dd>
        <dt>${esc(t().gpu)}</dt>${gpuLines(m)}
        <dt>${esc(t().disk)}</dt><dd>${gb(a.free_bytes)} <span class="dim">${esc(t().freeAt)} <span class="mono">${esc(a.dir)}</span></span></dd></dl>
        ${a.no_card ? `<div class="msg warn" id="no-card">${esc(tx(a.no_card))}</div>` : ''}
        <details><summary>${esc(t().features)}</summary>${verdicts}</details>
      </div>
      ${folders ? `<div class="panel" id="folders"><h2>${esc(t().folders)}</h2>${folders}<p class="meta">${esc(t().folderNoBackup)}</p></div>` : ''}
      <p class="meta" id="nothing-written">${esc(t().nothing)}</p>
      ${a.manifest.error ? `<div class="msg warn" id="no-release">${esc(t().noRelease)}<div class="meta">${esc(a.manifest.error)}</div></div>` : ''}
      <div class="actions"><button type="button" class="left" id="btn-close">${esc(t().close)}</button>
        ${S.manage && S.manage.installed ? `<button type="button" id="btn-manage">${esc(t().manageBack)}</button>` : ''}
        <button type="button" class="primary" id="btn-continue">${esc(t().cont)}</button></div>
    </section>`);
  wireFolds();
  $('#btn-continue').addEventListener('click', () => { S.step = skipHow() ? 3 : 2; if (S.step === 3) S.plan = null; render(); });
  $('#btn-close').addEventListener('click', exitSetup);
  const toManage = $('#btn-manage'); if (toManage) toManage.addEventListener('click', () => { S.view = 'manage'; render(); });
}

// ---- leaving: Exit, and stopping an install, end the program (spec setup-lifecycle) -----------------------------------------------------------

// closedPanel replaces the page with the closing state: it tries to close the tab and, when the browser does not let a page close itself (it only does it for
// tabs the page opened), says the tab can be closed.
function closedPanel(msg) {
  S.ended = true;
  $('#app').innerHTML = `<div class="panel" id="closed"><h1>${esc(t().closing)}</h1></div>`;
  const b = $('#job-banner'); if (b) b.hidden = true;
  try { window.close(); } catch (e) { /* not allowed: the text says so */ }
  setTimeout(() => { $('#app').innerHTML = `<div class="panel" id="closed"><h1>${esc(msg)}</h1><p>${esc(t().closedTab)}</p></div>`; }, 300);
}

// exitSetup is the Exit button: it ends the setup. With an install running it asks first (the same dialog as cancelling), because leaving would stop it.
async function exitSetup() {
  const running = (S.job && S.job.state === 'running') || (S.polled && S.polled.state === 'running');
  if (running) { cancelDialog(); return; }
  let r = {};
  try { r = await api('exit', {}); } catch (e) {
    if (e.code === 'install-running') { cancelDialog(); return; }
    if (!(e instanceof TypeError)) { showExitError(e.message); return; } // a TypeError is the server already gone: it is what we wanted
  }
  closedPanel(r.embedded ? t().closedStay : r.installed ? t().closedAfter : t().closed);
}

function showExitError(msg) {
  const el = document.createElement('div');
  el.className = 'msg bad'; el.id = 'exit-error'; el.textContent = t().exitFailed + ' ' + msg;
  const old = $('#exit-error'); if (old) old.remove();
  $('#app').prepend(el);
}

// cancelDialog is the question of stopping the install: keep what was downloaded, remove what this install added, or go on. Both ways of stopping end the setup.
function cancelDialog() {
  if ($('#cancel-dialog')) return;
  const tl = t();
  const el = document.createElement('div');
  el.id = 'cancel-dialog'; el.className = 'overlay';
  el.innerHTML = `<div class="dialog" role="dialog" aria-modal="true" aria-labelledby="cd-title">
    <h2 id="cd-title">${esc(tl.cdTitle)}</h2><p>${esc(tl.cdText)}</p>
    <div class="choice"><button type="button" data-cd="keep">${esc(tl.cdKeep)}</button><div class="meta">${esc(tl.cdKeepHint)}</div></div>
    <div class="choice"><button type="button" data-cd="remove">${esc(tl.cdRemove)}</button><div class="meta">${esc(tl.cdRemoveHint)}</div></div>
    <div class="actions"><button type="button" class="primary" data-cd="back">${esc(tl.cdBack)}</button></div></div>`;
  document.body.appendChild(el);
  const back = () => { document.removeEventListener('keydown', onKey); el.remove(); };
  const onKey = (e) => { if (e.key === 'Escape') back(); };
  document.addEventListener('keydown', onKey);
  el.querySelector('[data-cd="back"]').addEventListener('click', back);
  el.querySelector('[data-cd="back"]').focus();
  el.querySelectorAll('[data-cd="keep"],[data-cd="remove"]').forEach((b) => b.addEventListener('click', async () => {
    const remove = b.dataset.cd === 'remove';
    back();
    S.cancelling = true;
    $('#app').innerHTML = `<div class="panel" id="closed"><h1>${esc(tl.closing)}</h1></div>`;
    try { await api('cancel', { remove, exit: true }); } catch (e) {
      if (!(e instanceof TypeError)) { S.cancelling = false; render(); showExitError(e.message); return; }
    }
    closedPanel(remove ? tl.closedRemoved : tl.closedStopped);
  }));
}

// Inside a container (an LXC, a Docker one) there is no choosing how to install: the programs are installed natively, as they are, and the page goes from the machine to
// the choice of features. Docker inside a container is not what anybody wants, and the question of building it oneself stays in the command line.
function skipHow() {
  const a = S.machine && S.machine.report && S.machine.report.machine;
  return !!(S.machine && S.machine.container) || !!(a && a.container);
}

function howScreen() {
  const dockerOK = S.machine.docker, c = S.choices, onMac = S.machine.report.machine.os === 'darwin';
  const opt = (name, val, checked, title, desc, disabled) => `<label class="row ${disabled ? 'disabled' : ''}"><input type="radio" name="${name}" value="${val}" ${checked ? 'checked' : ''} ${disabled ? 'disabled' : ''}>
      <span class="grow"><strong>${esc(title)}</strong><div class="meta">${esc(desc)}</div></span></label>`;
  shell(`
    <section id="screen-how">
      <div class="panel"><h2>${esc(t().how)}</h2>
        ${opt('mode', 'native', c.mode === 'native', t().native, t().nativeD, false)}
        ${opt('mode', 'docker', c.mode === 'docker', t().docker, onMac ? t().dockerMac : dockerOK ? t().dockerD : t().dockerNo, !dockerOK || onMac)}</div>
      <div class="panel">
        ${opt('build', 'false', !c.build, t().binaries, t().binariesD + (S.machine.report.machine.os === 'windows' ? t().binariesWin : onMac ? t().binariesMac : ''), c.mode === 'docker')}
        ${opt('build', 'true', c.build, t().build, t().buildD, c.mode === 'docker')}</div>
      <div class="actions"><button type="button" class="left" id="btn-back">${esc(t().back)}</button><button type="button" class="primary" id="btn-continue">${esc(t().cont)}</button></div>
    </section>`);
  document.querySelectorAll('input[name=mode]').forEach((i) => i.addEventListener('change', () => { c.mode = i.value; if (c.mode === 'docker') c.build = false; render(); }));
  document.querySelectorAll('input[name=build]').forEach((i) => i.addEventListener('change', () => { c.build = i.value === 'true'; render(); }));
  $('#btn-back').addEventListener('click', () => { S.step = 1; render(); });
  $('#btn-continue').addEventListener('click', () => { S.step = 3; S.plan = null; render(); });
}

let planTimer = null;
function schedulePlan() { clearTimeout(planTimer); planTimer = setTimeout(loadPlan, 150); }
// The plan is asked at the first page already (prefetchPlan), so that it is there when the person reaches the choice of features: only if what they chose
// since then changed what the plan depends on is it asked again.
const planKey = () => JSON.stringify({ ...S.choices, features: undefined, accepted: undefined });
function prefetchPlan() {
  if (S.featuresSeeded || S.prefetch) return;
  const key = planKey();
  S.prefetch = { key, promise: api('plan', { ...S.choices, seed: true }).then(normalise) };
  S.prefetch.promise.catch(() => { S.prefetch = null; });
}
async function loadPlan() {
  try {
    if (!S.featuresSeeded) {
      // the first time: what fits is chosen (the server does it, in the same answer), the rest is left to the person
      let first;
      if (S.prefetch && S.prefetch.key === planKey()) first = await S.prefetch.promise;
      else first = normalise(await api('plan', { ...S.choices, seed: true }));
      S.prefetch = null;
      S.featuresSeeded = true;
      if (S.machine && !S.machine.dashboard) { // a release with no dashboard installs the server only, and says so
        S.choices.server_only = true;
        S.choices.features = first.seeded || [];
        first = normalise(await api('plan', S.choices));
      } else S.choices.features = first.seeded || [];
      S.plan = first;
    } else S.plan = normalise(await api('plan', S.choices));
    if (S.dropUnavailable) { // the device changed: what it cannot run is no longer chosen
      S.dropUnavailable = false;
      const no = new Set(S.plan.features.filter((f) => f.verdict === 'no').map((f) => f.id));
      if (S.choices.features.some((id) => no.has(id))) {
        S.choices.features = S.choices.features.filter((id) => !no.has(id));
        S.plan = normalise(await api('plan', S.choices));
      }
    }
    if (S.step === 3) whatScreen();
  } catch (e) {
    stopLoading();
    $('#app').insertAdjacentHTML('beforeend', `<div class="msg bad" id="page-error">${esc(e.message)}</div>`);
  }
}

// The checklist of what building needs: each tool with whether it is on this machine and the official link, and a button to check again while the person
// installs them. It asks the server (which looks on the machine) when the person chooses to build and every time they press the button.
function toolsPanel() {
  const T = S.tools;
  let body;
  if (S.toolsBusy && !T) body = `<p class="meta">${esc(t().toolsChecking)}</p>`;
  else if (S.toolsError) body = `<div class="msg bad">${esc(t().toolsError)} ${esc(S.toolsError)}</div>`;
  else if (!T) body = '';
  else {
    const missing = T.filter((x) => !x.found && !x.optional);
    body = T.map((x) => `<div class="row tool" data-tool="${esc(x.id)}">
        <span class="mark ${x.found ? 'ok' : 'no'}" aria-label="${esc(x.found ? t().toolsFound : t().toolsMissing)}">${x.found ? '✓' : '✗'}</span>
        <div class="grow"><strong>${esc(tx(x.name))}</strong>${x.optional ? ` <span class="meta">(${esc(t().toolsOptional)})</span>` : ''}
          <div class="meta">${esc(tx(x.note || {}))}${x.found && x.where ? ` · ${esc(x.where)}` : ''}</div>
          ${x.found ? '' : `<div class="meta"><a href="${esc(x.url)}" target="_blank" rel="noopener noreferrer">${esc(t().toolsGet)}</a> · <span class="mono">${esc(x.url)}</span></div>`}</div></div>`).join('')
      + `<div class="msg ${missing.length ? 'warn' : 'ok'}" id="tools-verdict">${esc(missing.length ? t().toolsSomeMissing : t().toolsAllOk)}</div>`
      + (missing.length ? `<p class="meta">${esc(t().toolsRestart)}</p>` : '');
  }
  return `<div class="panel" id="tools"><h2>${esc(t().toolsTitle)}</h2><p class="meta">${esc(t().toolsIntro)}</p>${body}
    <div class="actions"><button type="button" id="btn-tools" ${S.toolsBusy ? 'disabled' : ''}>${esc(S.toolsBusy ? t().toolsChecking : t().toolsRefresh)}</button></div></div>`;
}

async function loadTools() {
  S.toolsBusy = true; S.toolsError = '';
  const panel = $('#tools'); if (panel) panel.outerHTML = toolsPanel();
  wireTools(true);
  try { S.tools = (await api('tools')).tools || []; } catch (e) { S.toolsError = e.message; }
  S.toolsBusy = false;
  const again = $('#tools'); if (again) again.outerHTML = toolsPanel();
  wireTools(true);
}

function wireTools(noAuto) {
  const b = $('#btn-tools');
  if (b) b.addEventListener('click', loadTools);
  if (!noAuto && b && !S.tools && !S.toolsBusy && !S.toolsError) loadTools();
}

const BACKENDS = { cuda: 'CUDA', vulkan: 'Vulkan', metal: 'Metal', cpu: 'CPU' };
const backendName = (b) => BACKENDS[b] || b;

// The choice of where the engines run: the options come from the machine (the server lists them), each with what its programs weigh for the features
// ticked. In an install that already has engines it is shown as it was made, not as a choice.
function devicePanel(p, c, m) {
  if (c.mode === 'docker') return '';
  const opts = m.devices || [];
  if (!opts.length) return '';
  const weight = (id) => (p.device_weights || []).find((w) => w.id === id);
  const sel = S.deviceId || 'auto';
  if (p.device_locked) {
    const id = p.device === 'cpu' ? 'cpu' : (p.prefer ? `auto/${p.prefer}` : 'auto');
    const o = opts.find((x) => x.id === id) || opts[0];
    return `<div class="panel" id="device"><h2>${esc(t().deviceTitle)}</h2>
      <div class="row"><div class="grow"><strong>${esc(tx(o.label))}</strong></div></div><p class="meta" id="device-locked">${esc(t().deviceLocked)}</p></div>`;
  }
  const rows = opts.map((o) => {
    const w = weight(o.id);
    const size = w ? `${gb(w.program_bytes)} ${t().deviceWeight}${w.unknown && w.unknown.length ? ` ${t().deviceUnknown}` : ''}` : '';
    return `<label class="row"><input type="radio" name="device" value="${esc(o.id)}" ${o.id === sel ? 'checked' : ''}>
      <span class="grow"><strong>${esc(tx(o.label))}</strong>${o.experimental ? ` <span class="chip experimental">${esc(t().deviceExperimental)}</span>` : ''}</span>
      <span class="meta" data-device-weight="${esc(o.id)}">${esc(size)}</span></label>`;
  }).join('');
  const only = opts.length === 1 && !(m.report && m.report.machine && (m.report.machine.gpus || []).length) ? `<p class="meta">${esc(t().deviceOnly)}</p>` : '';
  // several cards: why none of them can be picked here
  const many = ((m.report && m.report.machine && m.report.machine.gpus) || []).length > 1 ? `<p class="meta" id="device-cards">${esc(t().deviceCards)}</p>` : '';
  return `<div class="panel" id="device"><h2>${esc(t().deviceTitle)}</h2><p class="meta">${esc(t().deviceIntro)}</p>${rows}${only}${many}</div>`;
}

function wireDevice(c) {
  document.querySelectorAll('input[name=device]').forEach((i) => i.addEventListener('change', () => {
    const o = (S.machine.devices || []).find((x) => x.id === i.value);
    if (!o) return;
    S.deviceId = o.id; c.device = o.device; c.backend = o.backend || '';
    // what the new device cannot run is no longer chosen; the rest of what the person ticked stays
    S.dropUnavailable = true;
    loadPlan();
  }));
}

// What the plan downloads that is not a model: every program and library with its weight, where it comes from and what is checked.
function programsPanel(p, c) {
  const items = (p.items || []).filter((it) => it.kind !== 'model');
  if (!items.length) return '';
  const title = (id) => { const f = p.features.find((x) => x.id === id); return f ? tx(f.title) : id; };
  const host = (it) => { try { return new URL(it.url).hostname; } catch (e) { return it.origin === 'nuget' ? 'nuget.org' : ''; } };
  const row = (it) => {
    const own = it.origin === 'built';
    const forWhat = (it.features || []).filter((x) => x !== 'base').map(title).join(', ');
    return `<div class="row program" data-program="${esc(it.id)}${it.variant ? '/' + esc(it.variant) : ''}"><div class="grow">
      <strong>${esc(it.title ? tx(it.title) : it.id)}</strong>${it.installed ? ` <span class="chip installed">${esc(t().programsInstalled)}</span>` : it.bundled ? ` <span class="chip bundled">${esc(t().programsBundled)}</span>` : ''}
      <div class="meta">${forWhat ? `${esc(t().programsFor)} ${esc(forWhat)} · ` : ''}${esc(own ? t().programsOwn : t().programsOther)}${host(it) ? ` · ${esc(t().programsFrom)} <span class="mono">${esc(host(it))}</span>` : ''}${it.sha256 ? ` · ${esc(t().programsSha)} <span class="mono">${esc(it.sha256.slice(0, 12))}…</span>` : ''}</div></div>
      <div class="meta">${it.size > 0 ? gb(it.size) : esc(t().programsSizeUnknown)}</div></div>`;
  };
  const unknown = p.program_unknown && p.program_unknown.length ? `<p class="meta">${esc(t().programsNotIncluded)}: ${esc(p.program_unknown.join(', '))}</p>` : '';
  // with every program in the package of the release nothing is downloaded for them (the models, if any, are counted apart): "0 MB" would read as an error
  const totals = p.program_download_bytes > 0
    ? `<p class="meta" id="programs-total"><strong>${esc(t().programsTotal)}: ${gb(p.program_download_bytes)}</strong> · ${esc(t().programsAll)}: ${gb(p.program_bytes)}</p>`
    : `<p class="meta" id="programs-total"><strong>${esc(t().programsNoDownload)}</strong> · ${esc(t().programsAll)}: ${gb(p.program_bytes)}</p>`;
  return `<div class="panel" id="programs"><h2>${esc(t().programsTitle)}</h2><p class="meta">${esc(t().programsIntro)}</p>
    <details class="fold" data-group="programs" ${groupOpen('programs', false) ? 'open' : ''}><summary><strong>${esc(t().programsAll)}</strong> <span class="meta">${items.length} · ${gb(p.program_bytes)}</span></summary>
      ${items.map(row).join('')}</details>${totals}${unknown}</div>`;
}

// the folder of models the person already has: it is looked into by the names of the catalog, what it has is not downloaded, and the folder is not changed
// the folders an install that already exists keeps its models and its results in: the ones outside the install (the link of models/, the folder of results) as the
// server reports them, and inside it the ones it makes; null for a folder with no install, where they are chosen
function foldersInUse() {
  const m = S.manage;
  if (!m || !m.installed || !sameFolder(m.dir, S.choices.dir)) return null;
  const by = {};
  ((S.machine && S.machine.folders) || []).forEach((f) => { by[f.role] = f.dir; });
  return { models: by.models || m.dir.replace(/[\\/]+$/, '') + '/models', media: by.results || m.dir.replace(/[\\/]+$/, '') + '/projects',
    insideModels: !by.models, insideMedia: !by.results };
}

// adding to an install that exists: its folders are shown, not asked (they are changed in Settings > Data, with a copy of what they hold); leaving them alone
// sends no folder, so nothing is moved or linked again
function foldersInUsePanel(u) {
  const tl = t();
  const row = (label, dir, inside) => `<div class="row"><div class="grow"><strong>${esc(label)}</strong> <span class="mono">${esc(dir)}</span>${inside ? `<div class="meta">${esc(tl.whereInsideInstall)}</div>` : ''}</div></div>`;
  const link = S.machine && S.machine.embedded ? `<p><a href="/settings/data" target="_blank" rel="noopener" id="folders-settings-link">${esc(tl.whereGoSettings)}</a></p>` : '';
  return `<div class="panel" id="local-models"><h2>${esc(tl.foldersTitle)}</h2><p class="meta">${esc(tl.whereExisting)}</p>
    <div id="folders-in-use">${row(tl.folderModels, u.models, u.insideModels)}${row(tl.folderResults, u.media, u.insideMedia)}</div>${link}</div>`;
}

function localModelsPanel(p, c) {
  const inUse = foldersInUse();
  if (inUse) return foldersInUsePanel(inUse);
  const tl = t(), lm = p.local_models;
  const inPlan = new Set((p.items || []).filter((it) => it.kind === 'model').map((it) => it.id));
  let result = '';
  if (lm && lm.error) {
    result = `<div class="msg warn" id="local-error">${esc(tl.localErrors[lm.error] || lm.error)}</div>`;
  } else if (lm && lm.dir) {
    const rows = (lm.models || []).map((m) => {
      const used = inPlan.has(m.id) && m.complete;
      const state = m.complete ? (inPlan.has(m.id) ? tl.localUsed : tl.localNotChosen) : tl.localIncomplete.replace('{n}', (m.missing || []).length);
      const size = (m.files || []).filter((f) => f.status !== 'size-differs').reduce((n, f) => n + f.size, 0);
      const differs = (m.files || []).some((f) => f.status === 'size-differs') ? ` · ${esc(tl.localDiffers)}` : '';
      return `<div class="row" data-local="${esc(m.id)}"><div class="grow"><strong>${esc(m.name)}</strong><div class="meta">${esc(state)}${differs}</div></div>
        <span class="chip ${used ? 'yes' : ''}">${esc(used ? tl.localChipUsed : tl.localChipNot)}</span><span class="meta">${gb(size)}</span></div>`;
    }).join('');
    const saved = p.local_bytes > 0 ? `<div class="msg ok" id="local-saved">${esc(tl.localSaved)} <strong>${gb(p.local_bytes)}</strong> ${esc(tl.localSaved2)}</div>` : `<div class="msg" id="local-nothing">${esc(tl.localNothing)}</div>`;
    const unknown = (lm.unrecognised || []).length ? `<details class="fold" id="local-unrecognised"><summary>${esc(tl.localUnknown.replace('{n}', lm.unrecognised.length + (lm.unrecognised_more || 0)))}</summary><div class="meta mono">${lm.unrecognised.map(esc).join('<br>')}${lm.unrecognised_more ? `<br>… +${lm.unrecognised_more}` : ''}</div></details>` : '';
    result = `${saved}${rows}${unknown}`;
  }
  const use = c.models_dir_use || (c.models_dir_keep ? 'keep' : 'read');
  const radio = (v, title, text) => `<label class="row"><input type="radio" name="models-use" value="${v}" ${use === v ? 'checked' : ''}><span class="grow"><strong>${esc(title)}</strong><div class="meta">${esc(text)}</div></span></label>`;
  const free = (label, bytes) => bytes ? `<div class="meta" data-free>${esc(label)}: <strong>${gb(bytes)}</strong></div>` : '';
  const warns = (p.blockers || []).filter((b) => (b.code || '').startsWith('folder-warning-')).map((b) => {
    const code = b.code.slice('folder-warning-'.length);
    return `<label class="row"><input type="checkbox" data-accept="${esc(code)}" ${(c.folders_accept || []).includes(code) ? 'checked' : ''}><span class="grow"><strong>${esc(tl.whereWarning)}</strong><div class="meta">${esc(tx(b.text))}</div></span><span class="meta">${esc(tl.whereAccept)}</span></label>`;
  }).join('');
  return `<div class="panel" id="local-models"><h2>${esc(tl.foldersTitle)}</h2>
    <p class="meta">${esc(tl.whereIntro)}</p>
    <h3>${esc(tl.whereModels)}</h3>
    <div class="dirrow"><input type="text" id="models-dir" value="${esc(c.models_dir || '')}" placeholder="${esc(tl.localPlaceholder)}" spellcheck="false" aria-label="${esc(tl.whereModels)}">
      ${S.canBrowse ? `<button type="button" id="btn-models-browse">${esc(tl.locBrowse)}</button>` : ''}
      ${c.models_dir ? `<button type="button" id="btn-models-clear">${esc(tl.localClear)}</button>` : ''}</div>
    ${c.models_dir ? `${radio('home', tl.whereHome, tl.whereHomeText)}${radio('read', tl.whereRead, tl.whereReadText)}${radio('keep', tl.localKeep, tl.localKeepText)}` : ''}
    ${use === 'home' ? free(tl.whereFreeModels, p.models_free_bytes) : ''}
    <div id="local-result" aria-live="polite">${use === 'home' ? '' : result}</div>
    ${modelsSummaryBlock(p)}
    <h3>${esc(tl.whereMedia)}</h3>
    <div class="dirrow"><input type="text" id="media-dir" value="${esc(c.media_dir || '')}" placeholder="${esc(tl.whereMediaPlaceholder)}" spellcheck="false" aria-label="${esc(tl.whereMedia)}">
      ${S.canBrowse ? `<button type="button" id="btn-media-browse">${esc(tl.locBrowse)}</button>` : ''}
      ${c.media_dir ? `<button type="button" id="btn-media-clear">${esc(tl.localClear)}</button>` : ''}</div>
    ${c.media_dir ? free(tl.whereFreeMedia, p.media_free_bytes) : ''}
    ${p.same_disk ? `<div class="msg" id="where-same">${esc(tl.whereSame)}</div>` : ''}
    ${warns}
    <p class="meta">${esc(tl.localNote)}</p></div>`;
}

// «38 models: 25 ready, 6 tight, 4 need another program, 3 do not fit»: what the models of the chosen folder do on this machine, with the detail to unfold.
// It is a warning: nothing here stops the install.
function modelsSummaryBlock(p) {
  const sm = p.folder_checks && p.folder_checks.models_summary;
  if (!sm) return '';
  const tl = t();
  const label = (f) => f.reasons.some((r) => r.code === 'missing_program') ? tl.fitNeedsProgram : f.reasons.some((r) => r.code === 'incomplete_files') ? tl.fitIncomplete : ({ ready: tl.fitReady, tight: tl.fitTight, unfit: tl.fitUnfit, unknown: tl.fitUnknown }[f.status] || f.status);
  const rows = (sm.items || []).map((it) => `<div class="row" data-fit="${esc(it.id)}" data-status="${esc(it.fit.status)}"><div class="grow"><strong>${esc(S.lang === 'en' && it.name_en ? it.name_en : it.name)}</strong>
      ${it.fit.reasons.map((r) => `<div class="meta">${esc(tx(r.text))}</div>`).join('')}</div><span class="chip ${esc(it.fit.status)}">${esc(label(it.fit))}</span></div>`).join('');
  return `<div class="msg" id="models-summary"><div id="models-summary-line">${esc(tx(sm.text))}</div>
    ${rows ? `<details class="fold"><summary>${esc(tl.modelsSummaryMore)}</summary>${rows}</details>` : ''}</div>`;
}

// the choice of installing the server only, with no dashboard (change add-server-only-install): offered for a native install
function serverOnlyPanel(p, c) {
  if (c.mode === 'docker') return '';
  const tl = t(), on = c.server_only || p.server_only;
  const note = !S.machine.dashboard ? tl.serverOnlyNoDash : (p.server_only && !c.server_only ? tl.serverOnlyKept : '');
  return `<div class="panel" id="server-only"><label class="row"><input type="checkbox" id="server-only-box" ${on ? 'checked' : ''} ${p.server_only && !c.server_only ? 'disabled' : ''}>
    <span class="grow"><strong>${esc(tl.serverOnlyTitle)}</strong><div class="meta">${esc(tl.serverOnlyText)}</div>${note ? `<div class="meta" id="server-only-note">${esc(note)}</div>` : ''}</span></label></div>`;
}

// on the management screen: an install that is the server only says so and, when the release carries a dashboard, offers to add it
function serverOnlyManagePanel(m) {
  if (!m.server_only) return S.dashboardAdded ? `<div class="msg ok" id="dashboard-added">${esc(t().serverOnlyAdded)}</div>` : '';
  return `<div class="panel" id="server-only-manage"><div class="msg">${esc(t().serverOnlyManage)}</div>
    ${m.can_add_dashboard ? `<button type="button" id="btn-add-dashboard">${esc(t().serverOnlyAdd)}</button>` : ''}</div>`;
}

function wireServerOnlyManage(m) {
  const b = $('#btn-add-dashboard');
  if (!b) return;
  b.addEventListener('click', async () => {
    b.disabled = true;
    try { S.manage = await api('manage/dashboard', { dir: m.dir }); S.dashboardAdded = true; } catch (e) { const box = $('#open-error'); box.hidden = false; box.textContent = e.message; b.disabled = false; return; }
    if (S.view === 'manage') manageScreen();
  });
}

function wireServerOnly(c) {
  const box = $('#server-only-box');
  if (box) box.addEventListener('change', async () => { c.server_only = box.checked; S.plan = normalise(await api('plan', c)); whatScreen(); });
}

function wireLocalModels(c, p) {
  const recompute = async () => { S.plan = normalise(await api('plan', c)); whatScreen(); };
  const box = $('#models-dir');
  if (!box) return;
  box.addEventListener('change', () => { c.models_dir = box.value.trim(); if (!c.models_dir_use) c.models_dir_use = 'read'; recompute(); });
  const clear = $('#btn-models-clear');
  if (clear) clear.addEventListener('click', () => { c.models_dir = ''; c.models_dir_keep = false; c.models_dir_use = 'read'; recompute(); });
  document.querySelectorAll('input[name="models-use"]').forEach((r) => r.addEventListener('change', () => {
    c.models_dir_use = r.value; c.models_dir_keep = r.value === 'keep'; recompute();
  }));
  const media = $('#media-dir');
  if (media) media.addEventListener('change', () => { c.media_dir = media.value.trim(); recompute(); });
  const mclear = $('#btn-media-clear');
  if (mclear) mclear.addEventListener('click', () => { c.media_dir = ''; recompute(); });
  document.querySelectorAll('input[data-accept]').forEach((a) => a.addEventListener('change', () => {
    const code = a.dataset.accept, list = (c.folders_accept || []).filter((x) => x !== code);
    if (a.checked) list.push(code);
    c.folders_accept = list; recompute();
  }));
  const pick = (btn, get, set) => btn && btn.addEventListener('click', async () => {
    btn.disabled = true; btn.textContent = t().locBrowsing;
    try {
      const r = await pickFolder(get() || c.dir, true); // inside the app, the dialog of the app
      if (!r.cancelled) { set(r.dir); await recompute(); return; }
    } catch (e) { /* the box is still there */ }
    btn.disabled = false; btn.textContent = t().locBrowse;
  });
  pick($('#btn-models-browse'), () => c.models_dir, (d) => { c.models_dir = d; });
  pick($('#btn-media-browse'), () => c.media_dir, (d) => { c.media_dir = d; });
}

// the commercial use of what the feature installs, as the catalog says it: visible before choosing it
function commercialNote(f) {
  const k = { yes: 'commercialYes', no: 'commercialNo', conditions: 'commercialConditions', unknown: 'commercialUnknown' }[f.commercial];
  return k ? `<div class="meta commercial ${esc(f.commercial)}" data-commercial="${esc(f.commercial)}">${esc(t()[k])}</div>` : '';
}

// «models already downloaded, the program is missing»: what is in the folder of models is not downloaded again, and what is left is said
function modelsThereNote(f) {
  if (!f.models_present) return '';
  const text = f.program_missing ? (f.remaining_bytes ? t().featModelsMissingProgram.replace('%LEFT%', gb(f.remaining_bytes)) : t().featModelsMissingProgramNoSize) : t().featModelsThere;
  return `<div class="meta models-there" data-models-there="${esc(f.id)}">${esc(text.replace('%MODELS%', gb(f.models_bytes || 0)))}</div>`;
}

// the feature the address named is brought into view once the screen is drawn
function anchorScroll() {
  if (!S.anchorFeature) return;
  const box = document.querySelector('[data-feature="' + S.anchorFeature + '"]');
  if (!box) return;
  const group = box.closest('details'); if (group) group.open = true;
  box.closest('label').scrollIntoView({ block: 'center' });
  box.closest('label').classList.add('anchored');
  S.anchorFeature = null;
}

function whatScreen() {
  const p = S.plan, c = S.choices, m = S.machine;
  if (!p) { loadingScreen('screen-what', t().loadPlan, 3); loadPlan(); return; }
  stopLoading();
  const byArea = {};
  p.features.filter((f) => !f.essential).forEach((f) => { (byArea[f.area] = byArea[f.area] || []).push(f); });
  const row = (f) => {
    return `<label class="row"><input type="checkbox" data-feature="${esc(f.id)}" ${f.selected ? 'checked' : ''}>
      <span class="grow"><strong>${esc(tx(f.title))}</strong><div class="meta">${esc(tx(f.reason))}${f.backend && c.mode !== 'docker' ? ` · ${esc(t().featBackend)} ${esc(backendName(f.backend))}` : ''}</div>${tx(f.fallback) ? `<div class="meta fallback">${esc(tx(f.fallback))}</div>` : ''}${modelsThereNote(f)}${commercialNote(f)}</span>
      ${f.installed ? `<span class="chip installed">${esc(t().featInstalled)}</span>` : ''}${f.new ? `<span class="chip new">${esc(t().featNew)}</span>` : ''}<span class="chip ${esc(f.verdict)}">${esc(t().verdict[f.verdict] || f.verdict)}</span>${f.size_bytes ? `<span class="meta">${gb(f.size_bytes)}</span>` : ''}</label>`;
  };
  // what the models of some features weigh and how long they take at two speeds: the person sees what the optional part costs before choosing it
  // only what is missing is counted: a feature the install already has weighs nothing more, and one whose models are there (the program is missing) weighs what is left
  const missing = (f) => f.installed ? 0 : (f.models_present ? (f.remaining_bytes || 0) : (f.size_bytes || 0));
  const weigh = (list) => list.reduce((n, f) => n + missing(f), 0);
  const howLong = (bytes) => bytes > 0 ? `${gb(bytes)} · ${esc(humanTime((bytes * 8) / 100e6))} ${esc(t().at100)} · ${esc(humanTime((bytes * 8) / 25e6))} ${esc(t().at25)}` : '';
  // what a list of features weighs, always with something after it: its size and time; «nothing to download» when all of it is there already; «not known» when a size is not
  const weight = (list) => { if (!list.length) return esc(t().nothingChosen); const b = weigh(list); return b > 0 ? howLong(b) : esc(list.every((f) => f.installed || (f.models_present && !f.program_missing)) ? t().nothingToGet : t().sizeNotKnown); };
  // the essential package: the features with which Veritmo works; a group that starts open. The rest are groups that start closed (unless the person
  // already chose something in them or opened them).
  const essentials = p.features.filter((f) => f.essential);
  const essentialBox = essentials.length ? `<details class="fold area essential" id="essential" data-group="essential" ${groupOpen('essential', true) ? 'open' : ''}>
    <summary><strong>${esc(t().essentialTitle)}</strong> <span class="meta">${essentials.filter((f) => f.selected).length}/${essentials.length} ${esc(t().groupChosen)}</span></summary>
    <p class="meta">${esc(t().essentialText)} <span id="essential-weight">${essentials.every((f) => f.installed) ? esc(t().essentialsHave) : weight(essentials.filter((f) => f.selected))}</span></p>${essentials.map(row).join('')}</details>` : '';
  const optional = p.features.filter((f) => !f.essential);
  const optionalChosen = optional.filter((f) => f.selected);
  const areas = m.report.areas.map((ar) => (byArea[ar.id] || []).length ? `<details class="fold area" data-group="area:${esc(ar.id)}" ${groupOpen('area:' + ar.id, false) ? 'open' : ''}>
    <summary><strong>${esc(tx(ar.title))}</strong> <span class="meta">${(byArea[ar.id] || []).filter((f) => f.selected).length}/${(byArea[ar.id] || []).length} ${esc(t().groupChosen)}</span></summary>${(byArea[ar.id] || []).map(row).join('')}</details>` : '').join('');
  const optionalBox = optional.length ? `<div class="optional" id="optional"><h3>${esc(t().optionalTitle)}</h3>
    <p class="meta">${esc(t().optionalText)}</p>
    ${optional.some((f) => f.preselected) ? `<p class="meta" id="optional-all">${esc(t().optionalAll)} ${weight(optional.filter((f) => f.preselected))}</p>` : ''}
    <p class="meta" id="optional-weight">${optionalChosen.length ? esc(t().optionalChosen) + ' ' + weight(optionalChosen) : esc(t().optionalNone)}</p>
    <div class="actions" style="justify-content:flex-start;margin-top:0"><button type="button" id="btn-essential-only">${esc(t().onlyEssential)}</button> <button type="button" id="btn-everything">${esc(t().everything)}</button></div>
    ${areas}</div>` : '';
  // with the models in a shared folder (a container whose models are on a NAS) the install folder only holds the programs: that is what is measured
  // against its disk, and the models are measured against the folder they go to
  const shared = !!p.shared_models;
  // the time is of everything that is downloaded, wherever it goes: the models too (minus what is already there)
  const need = shared ? p.install_bytes : p.needed_bytes, free = p.free_bytes;
  const modelsNeed = shared ? Math.max(0, p.needed_bytes - p.install_bytes) : 0, modelsFree = p.models_free_bytes || 0;
  const pct = free > 0 ? Math.min(100, Math.round((need / free) * 100)) : 0;
  const pctModels = modelsFree > 0 ? Math.min(100, Math.round((modelsNeed / modelsFree) * 100)) : 0;
  const cls = p.blockers.some((b) => b.code === 'no-disk') ? 'bad' : (p.warnings.length ? 'warn' : '');
  const licenceRow = (l) => {
    const full = l.territory || l.policy || l.request;
    const text = t().acceptTyped.replace('%NAME%', l.name).replace('%ID%', l.id || '').replace('%PARTS%', full ? t().acceptParts : '');
    const es = S.lang !== 'en', lines = [(es && l.summary_es) || l.summary, (es && l.territory_es) || l.territory, (es && l.policy_es) || l.policy, (es && l.request_es) || l.request].filter(Boolean).map((s) => `<div class="meta">${esc(s)}</div>`).join('');
    return `<div class="row"><div class="grow"><strong>${esc(l.subject)}</strong> — ${l.url ? `<a href="${esc(l.url)}" target="_blank" rel="noopener">${esc(l.name)}</a>` : esc(l.name)}${l.version ? ` <span class="meta">(${esc(l.version)})</span>` : ''}
      ${lines}
      ${l.id && !l.accepted ? `<div class="meta" style="margin-top:6px">${esc(text)}</div><input type="text" class="accept-input" data-licence="${esc(l.id)}" autocomplete="off" spellcheck="false" aria-label="${esc(t().accept)}" value="${esc(S.typed[l.id] || '')}">` : ''}
      ${l.id && l.accepted ? `<div class="meta">✓ ${esc(t().accept)}</div>` : ''}</div></div>`;
  };
  const licences = p.licences.length ? `<div class="panel" id="licences"><h2>${esc(t().licences)}</h2>${p.licences.map(licenceRow).join('')}</div>` : '';
  const tools = c.build ? toolsPanel() : '';
  const cmds = p.commands && p.commands.length ? `<div class="panel" id="commands"><h2>${esc(t().commands)}</h2>${p.commands_note ? `<p class="meta">${esc(tx(p.commands_note))}</p>` : ''}<pre class="mono meta">${esc(p.commands.join('\n'))}</pre></div>` : '';
  const unknown = p.unknown_sizes && p.unknown_sizes.length ? `<p class="meta">${esc(t().unknownSize)} ${esc(p.unknown_sizes.join(', '))}</p>` : '';
  const msgs = p.blockers.map((b) => `<div class="msg bad">${esc(tx(b.text))}</div>`).join('') + p.warnings.map((b) => `<div class="msg warn">${esc(tx(b.text))}</div>`).join('');
  const hasRelease = !S.machine.manifest.error || c.build || c.mode === 'docker';
  shell(`
    <section id="screen-what">
      ${locationPanel(c, need, p)}
      ${serverOnlyPanel(p, c)}
      ${localModelsPanel(p, c)}
      ${devicePanel(p, c, m)}
      <div class="panel">${essentialBox}${optionalBox}</div>
      ${programsPanel(p, c)}
      ${licences}${tools}${cmds}
      <div class="panel"><div>${esc(shared ? t().totalHere : t().total)} <strong id="needed">${gb(need)}</strong> ${esc(t().of)} <strong>${gb(free)}</strong> ${esc(t().free)}</div>
        <div class="bar ${cls}" style="margin-top:8px"><i style="width:${pct}%"></i></div>
        ${shared ? `<div style="margin-top:10px" id="models-needed">${esc(t().totalModels)} <strong>${gb(modelsNeed)}</strong> ${esc(t().totalModelsIn)} <span class="mono">${esc(p.shared_models)}</span>: ${esc(t().of)} <strong>${gb(modelsFree)}</strong> ${esc(t().free)}</div>
        <div class="bar ${cls}" style="margin-top:8px"><i style="width:${pctModels}%"></i></div>` : ''}${unknown}${msgs}${timePanel(p.download_bytes || 0, c.build)}</div>
      <div class="actions"><button type="button" class="left" id="btn-back">${esc(t().back)}</button>
        <button type="button" class="primary" id="btn-install" ${p.blockers.length || !hasRelease ? 'disabled' : ''}>${esc(t().install)}</button></div>
    </section>`);
  wireFolds();
  wireDevice(c);
  wireTools();
  document.querySelectorAll('[data-feature]').forEach((i) => i.addEventListener('change', () => {
    const id = i.dataset.feature;
    c.features = i.checked ? [...new Set([...c.features, id])] : c.features.filter((x) => x !== id);
    loadPlan();
  }));
  const only = $('#btn-essential-only');
  if (only) only.addEventListener('click', () => { c.features = p.features.filter((f) => f.essential && f.preselected && !f.needs_acceptance).map((f) => f.id); loadPlan(); });
  const all = $('#btn-everything');
  if (all) all.addEventListener('click', () => { c.features = p.features.filter((f) => f.preselected && !f.needs_acceptance).map((f) => f.id); loadPlan(); });
  wireLocation(c, need);
  wireLocalModels(c, p);
  wireServerOnly(c);
  document.querySelectorAll('.accept-input').forEach((ai) => ai.addEventListener('input', () => {
    const id = ai.dataset.licence;
    S.typed[id] = ai.value;
    if (ai.value.trim() === id && !c.accepted.includes(id)) { c.accepted = c.accepted.concat([id]); loadPlan(); }
  }));
  $('#btn-back').addEventListener('click', () => { S.step = skipHow() ? 1 : 2; render(); });
  $('#btn-install').addEventListener('click', startInstall);
}

async function startInstall() {
  S.step = 4; S.polled = { state: 'running', items: [], error: '' }; render();
  try { await api('install', S.choices); } catch (e) {
    // another page of this setup already started it: that install is the one to show, not a failure
    const now = await api('progress').catch(() => null);
    if (!(now && now.state === 'running')) { S.polled = { state: 'failed', items: [], error: e.message, elsewhere: e.code === 'install-elsewhere' ? e.data : null }; render(); return; }
  }
  watchJob();
  poll();
}

async function poll() {
  try { S.polled = await api('progress'); } catch (e) { S.polled = { state: 'failed', items: [], error: e.message }; }
  if (S.step === 4) installScreen();
  if (S.polled.state === 'running') setTimeout(poll, 700);
}

// "about 12 min", "about 1 h 05 min": how long the downloads that are left take, from the speed measured.
function fmtEta(sec) {
  if (sec < 60) return t().underMin;
  const min = Math.round(sec / 60);
  if (min < 60) return `${t().about} ${min} min`;
  return `${t().about} ${Math.floor(min / 60)} h ${String(min % 60).padStart(2, '0')} min`;
}

function etaLine(p) {
  const e = p.estimate;
  if (p.state !== 'running' || !e || !(e.remaining_bytes > 0)) return '';
  const parts = [`${t().left} ${gb(e.remaining_bytes)} ${t().toDownload}${e.approximate ? ' ' + t().orMore : ''}`];
  if (e.eta_seconds > 0) parts.push(`${fmtEta(e.eta_seconds)} ${t().atSpeed} ${Math.max(1, Math.round(e.rate / 1048576))} MB/s`);
  else parts.push(t().measuring);
  return `<div class="meta" id="eta" data-testid="eta">${esc(parts.join(' · '))}</div>`;
}

// ---- the items of an install in three folds: models, files and the rest ----------------------------------------------------------------------

// groupOf says which fold an item belongs to by its key ("model/sd-1-5/", "archive/sd/metal", "nuget/libtorch/cpu").
function groupOf(key) {
  if (key.startsWith('model/')) return 'models';
  if (key.startsWith('archive/') || key.startsWith('file/')) return 'files';
  return 'rest';
}

// which folds are open: what the person chose (kept between the repaints of the progress, which happen every second), else the fold decides
function groupOpen(g, auto) { return S.open && g in S.open ? S.open[g] : auto; }

// folds renders items in the three folds. rowOf(item) is the HTML of a row; summaryOf(items) the text next to the name of the fold; autoOpen(items) whether
// the fold is open when the person has not chosen (the one that has something going on).
function folds(items, keyOf, rowOf, summaryOf, autoOpen) {
  const by = { models: [], files: [], rest: [] };
  items.forEach((it) => by[groupOf(keyOf(it))].push(it));
  const names = { models: t().groupModels, files: t().groupFiles, rest: t().groupRest };
  return ['models', 'files', 'rest'].filter((g) => by[g].length).map((g) => `
    <details class="fold" data-group="${g}" ${groupOpen(g, autoOpen(by[g])) ? 'open' : ''}>
      <summary><strong>${esc(names[g])}</strong> <span class="meta">${by[g].length} · ${esc(summaryOf(by[g]))}</span></summary>
      ${by[g].map(rowOf).join('')}
    </details>`).join('');
}

function wireFolds() {
  document.querySelectorAll('details[data-group]').forEach((d) => d.addEventListener('toggle', () => { S.open = S.open || {}; S.open[d.dataset.group] = d.open; }));
}

// ---- where to install: the disks, the folder, and what is wrong with it before anything is written ------------------------------------------

// timePanel gives an honest range: the size is known and the speed is not, so it shows what it would take at a few typical speeds, as examples.
function humanTime(sec) {
  const tl = t(), m = Math.round(sec / 60);
  if (m < 1) return tl.timeLess;
  return m >= 60 ? `${Math.floor(m / 60)} ${tl.timeH} ${m % 60} ${tl.timeM}` : `${m} ${tl.timeM}`;
}
function timePanel(need, build) {
  const tl = t();
  if (!(need > 0)) return '';
  const rows = [50, 100, 300, 1000].map((mbit) => `<dt>${esc(tl.timeRow.replace('{speed}', mbit))}</dt><dd>${esc(humanTime((need * 8) / (mbit * 1e6)))}</dd>`).join('');
  return `<div class="meta" id="time-estimate"><strong>${esc(tl.timeTitle)}</strong> — ${esc(tl.timeIntro.replace('{need}', gb(need)))}<dl>${rows}</dl>
    <p>${esc(tl.timeNote)}</p>${build ? `<p>${esc(tl.timeBuild)}</p>` : ''}</div>`;
}

function locationPanel(c, need, p) {
  const tl = t();
  const intro = p && p.shared_models
    ? tl.locIntroShared.replace('{need}', gb(need)).replace('{models}', gb(Math.max(0, p.needed_bytes - p.install_bytes))).replace('{folder}', p.shared_models).replace('{mfree}', gb(p.models_free_bytes || 0))
    : tl.locIntro.replace('{need}', gb(need));
  const vols = (S.volumes || []).map((v) => `<button type="button" class="vol ${sameFolder(c.dir, v.suggest) ? 'on' : ''}" data-suggest="${esc(v.suggest)}">
      <strong>${esc(v.name)}</strong>${v.boot ? ` <span class="meta">${esc(tl.locBoot)}</span>` : ''}<span class="meta">${gb(v.free_bytes)} ${esc(tl.free)} ${esc(tl.of)} ${gb(v.total_bytes)}</span></button>`).join('');
  return `<div class="panel" id="location"><h2>${esc(tl.locTitle)}</h2>
    <p class="meta">${esc(intro)}</p>
    ${vols ? `<div id="volumes">${vols}</div>` : '<div id="volumes"></div>'}
    <div class="dirrow"><input type="text" id="dir" value="${esc(c.dir)}" spellcheck="false" aria-label="${esc(tl.folder)}">
      ${S.canBrowse ? `<button type="button" id="btn-browse">${esc(tl.locBrowse)}</button>` : ''}</div>
    <div id="location-status" aria-live="polite">${S.locNote ? `<div class="msg">${esc(S.locNote)}</div>` : ''}</div></div>`;
}

function sameFolder(a, b) { return !!a && !!b && a.replace(/[\\/]+$/, '') === b.replace(/[\\/]+$/, ''); }

// problemText says a problem of a folder in words, with the numbers it needs
function problemText(p, loc) {
  return (t().locProblems[p.code] || p.code).replace('{need}', gb(loc.need_bytes)).replace('{free}', gb(loc.free_bytes));
}

// checkLocation asks the server about the folder in the box and says what is wrong with it; an error keeps the install button off
async function checkLocation(c, need) {
  const box = $('#location-status');
  if (!box || !c.dir) return;
  let loc;
  try { loc = await api('location?dir=' + encodeURIComponent(c.dir) + '&need=' + (need || 0)); } catch (e) { return; }
  if (c.dir !== $('#dir').value.trim() && !(loc.dir && loc.dir === $('#dir').value.trim())) return; // the person kept typing: this answer is old
  if (loc.dir && loc.dir !== c.dir && c.dir.startsWith('~')) { c.dir = loc.dir; $('#dir').value = loc.dir; }
  S.locBad = loc.problems.some((p) => p.severity === 'error');
  const lines = loc.problems.map((p) => `<div class="msg ${p.severity === 'error' ? 'bad' : p.severity === 'warn' ? 'warn' : ''} loc-${esc(p.code)}">${esc(problemText(p, loc))}</div>`).join('');
  box.innerHTML = (S.locNote ? `<div class="msg">${esc(S.locNote)}</div>` : '') + (lines || `<div class="msg ok" id="loc-ok">${esc(t().locOk)}</div>`);
  const install = $('#btn-install');
  if (install) install.disabled = S.locBad || (S.plan && (S.plan.blockers.length > 0));
}

function wireLocation(c, need) {
  const recompute = async () => {
    const a = normalise(await api('plan', c)); S.plan = a; S.machine.free_bytes = a.free_bytes; whatScreen();
  };
  $('#dir').addEventListener('change', (e) => { c.dir = e.target.value.trim(); S.locNote = ''; recompute(); });
  let timer = null;
  $('#dir').addEventListener('input', (e) => { // the check goes with the typing; the plan only when the box is left
    c.dir = e.target.value.trim(); clearTimeout(timer); timer = setTimeout(() => checkLocation(c, need), 350);
  });
  document.querySelectorAll('button.vol').forEach((b) => b.addEventListener('click', () => { c.dir = b.dataset.suggest; S.locNote = ''; recompute(); }));
  const browse = $('#btn-browse');
  if (browse) browse.addEventListener('click', async () => {
    browse.disabled = true; browse.textContent = t().locBrowsing;
    try {
      const r = await pickFolder(c.dir, false);
      if (!r.cancelled) { c.dir = r.dir; S.locNote = r.appended ? t().locAppended : ''; await recompute(); return; }
    } catch (e) { S.locNote = e.message; }
    browse.disabled = false; browse.textContent = t().locBrowse;
  });
  if (!S.volumes) { // the disks are read once, and drawn where they go without painting the screen again
    api('volumes').then((v) => { S.volumes = v.volumes; S.canBrowse = v.can_browse || inApp(); if (!S.view && S.step === 3) whatScreen(); }).catch(() => { S.volumes = []; });
  }
  checkLocation(c, need);
}

// ---- the icon that opens Veritmo --------------------------------------------------------------------------------------------------------------

// iconWhere says where the icon is, in the words of each system
function iconWhere() {
  const os = (S.machine && S.machine.report && S.machine.report.machine && S.machine.report.machine.os) || '';
  return (t().iconWhere[os] || t().iconWhere.linux);
}

// iconNote is what the page says about the icon: where it is and that it opens Veritmo; what could not be made is said plainly, with the way to open it
function iconNote(icons, failed) {
  const parts = [];
  if (icons && icons.length) parts.push(`<div class="msg ok" id="icon-note">${esc(t().iconHere.replace('{where}', iconWhere()))}</div>`);
  (failed || []).forEach((f) => parts.push(`<div class="msg warn icon-failed">${esc(t().iconFailed.replace('{path}', f.path || 'Veritmo').replace('{reason}', f.reason))}</div>`));
  return parts.join('');
}

// wherePanel tells where everything is, to be read once Veritmo is installed: the address, the icon (and what to do when there is none), the folder, the log
// and how it goes. withIcon is false where the icon has its own place on the screen.
// newFeaturesPanel lists what fits the machine now and did not at the install (m.new, from the server): the person may have a new card or more memory.
function newFeaturesPanel(m) {
  const list = m.new || [];
  if (!list.length) return '';
  const rows = list.map((f) => `<div class="row"><span class="grow"><strong>${esc(tx(f.title))}</strong>
    <div class="meta">${esc((t().verdict || {})[f.was] || f.was)} → ${esc((t().verdict || {})[f.now] || f.now)} · ${esc(tx(f.reason))}</div></span></div>`).join('');
  return `<div class="panel" id="manage-new"><h3>${esc(t().manageNewTitle)}</h3><div class="meta">${esc(t().manageNewHint)}</div>${rows}</div>`;
}

// whereOf is where everything is as this page was reached: served by the server of the install, the address is the one it was opened with (the one of the
// container, the name of the host), not the local one the install would have on its own machine
function whereOf(m) {
  if (!m.where) return m.where;
  return m.embedded ? Object.assign({}, m.where, { url: location.origin + '/' }) : m.where;
}
const isLocalHost = (h) => h === 'localhost' || h === '127.0.0.1' || h === '[::1]' || h === '::1';

function wherePanel(w, icons, failed, withIcon) {
  if (!w) return '';
  const tl = t();
  let onlyHere = true;
  try { onlyHere = isLocalHost(new URL(w.url).hostname); } catch (e) { /* the note of a local address stays */ }
  const open = (w.start_script ? `<code class="mono">${esc(w.start_script)}</code>` : `<code class="mono">veritmo open --dir "${esc(w.dir)}"</code>`);
  const hasIcon = icons && icons.length;
  const iconPart = !withIcon ? '' : (hasIcon ? iconNote(icons, failed)
    : `${iconNote([], failed)}<div class="msg warn" id="no-icon">${esc(tl.whereNoIcon)} ${open}</div>`);
  return `<div class="panel" id="where"><h3>${esc(tl.whereTitle)}</h3>
    ${iconPart}
    <dl>
      <dt>${esc(tl.whereApp)}</dt><dd><a href="${esc(w.url)}" target="_blank" rel="noopener" id="where-url">${esc(w.url)}</a><div class="meta">${esc(onlyHere ? tl.whereAppNote : tl.whereAppNoteRemote)}</div></dd>
      ${hasIcon || !withIcon ? `<dt>${esc(S.machine && S.machine.desktop === false ? tl.whereOpenPlain : tl.whereOpenAlt)}</dt><dd>${open}</dd>` : ''}
      <dt>${esc(tl.whereFolder)}</dt><dd class="mono">${esc(w.dir)}</dd>
      ${w.log ? `<dt>${esc(tl.whereLog)}</dt><dd class="mono">${esc(w.log)}</dd>` : ''}
    </dl>
    <p class="meta">${esc(tl.whereServer)}</p>
    <p class="meta">${esc(S.machine && S.machine.desktop === false ? tl.whereRemoveNoIcon : tl.whereRemove)}</p></div>`;
}

// ---- an install that is already there: what it holds, and taking it out -----------------------------------------------------------------------

function serverNote(m) {
  if (!m.server || !m.server.running) return `<div class="msg" id="server-note">${esc(t().manageServerOff)}</div>`;
  // the one that is serving this very page: known, and it hands its own removal over to a helper
  if (m.server.serving) return `<div class="msg ok" id="server-note">${esc(t().manageServerServing)}</div>`;
  // the one of this folder started by hand is not a warning about something unknown: it is known, only this page cannot stop it
  if (m.server.here && !m.server.ours) return `<div class="msg ok" id="server-note">${esc(t().manageServerHere)}</div>`;
  if (m.server.ours) return `<div class="msg ok" id="server-note">${esc(t().manageServerOurs)}</div>`;
  return `<div class="msg warn" id="server-note">${esc(t().manageServerUnknown)}</div>`;
}

// every install of this machine, to move between them: each folder has its own record, and removing one does not touch the others
async function loadInstalls() {
  try { S.installs = (await api('installs')).installs || []; } catch (e) { S.installs = []; }
}
function installsPanel(current) {
  const list = S.installs || [];
  if (list.length < 2 && !(list.length === 1 && !sameFolder(list[0].dir, current))) return '';
  const rows = list.map((i) => `<div class="row"><div class="grow mono">${esc(i.dir)}<div class="meta">${gb(i.total_bytes)}${sameFolder(i.dir, current) ? ' · ' + esc(t().othersHere) : ''}</div></div>
    ${sameFolder(i.dir, current) ? '' : `<button type="button" data-switch="${esc(i.dir)}">${esc(t().othersManage)}</button>`}</div>`).join('');
  return `<div class="panel" id="installs"><h3>${esc(t().othersTitle)}</h3><div class="meta">${esc(t().othersHint)}</div>${rows}</div>`;
}
async function switchInstall(dir) {
  try { S.manage = await api('manage?dir=' + encodeURIComponent(dir)); S.choices.dir = dir; S.view = 'manage'; } catch (e) { /* stays where it was */ }
  render();
}

// the files of an installed item, folded under it with their size: closed until you open it, and it stays as you left it
function itemFiles(it) {
  const tl = t(), list = it.list || [], head = `${gb(it.size)} · ${it.files} ${esc(it.files === 1 ? tl.manageFile : tl.manageFiles)}`;
  if (!list.length) return `<div class="meta">${head}</div>`;
  const g = 'mfiles:' + it.key;
  const rows = list.map((f) => `<div class="file-row"><span class="mono">${esc(f.path)}</span><span class="meta">${gb(f.size)}</span></div>`).join('');
  const more = it.more ? `<div class="meta file-more">${esc(tl.manageMoreFiles.replace('{n}', it.more))}</div>` : '';
  return `<details class="files" data-group="${esc(g)}" ${groupOpen(g, false) ? 'open' : ''}><summary class="meta">${head}</summary>${rows}${more}</details>`;
}

function manageScreen() {
  const m = S.manage;
  const rows = folds(m.items, (it) => it.key, (it) => `<div class="row" data-item="${esc(it.key)}"><div class="grow"><strong>${esc(nameOf(it))}</strong>
      ${itemFiles(it)}</div>
      <button type="button" data-remove="${esc(it.key)}">${esc(t().manageRemoveOne)}</button></div>`,
    (items) => gb(items.reduce((n, it) => n + it.size, 0)), () => true);
  shell(`
    <section id="screen-manage">
      <div class="panel"><h2>${esc(t().manageTitle)}</h2>
        <dl><dt>${esc(t().manageFolder)}</dt><dd class="mono">${esc(m.dir)}</dd><dt>${esc(t().manageTakes)}</dt><dd>${gb(m.total_bytes)}</dd></dl>
        ${serverNote(m)}
        ${m.desktop === false ? '' : `${m.icons && m.icons.length ? iconNote(m.icons, S.iconFailed) : `<div class="msg" id="icon-note">${esc(t().iconNone)}</div>${iconNote([], S.iconFailed)}`}
        <button type="button" id="btn-icon">${esc(m.icons && m.icons.length ? t().iconRemake : t().iconMake)}</button>`}</div>
      ${serverOnlyManagePanel(m)}
      ${wherePanel(whereOf(m), m.icons, [], false)}
      <div class="panel"><h3>${esc(t().manageItems)}</h3>${rows || `<div class="meta">${esc(t().removeNothing)}</div>`}</div>
      <div id="found-slot"></div>
      ${installsPanel(m.dir)}
      ${newFeaturesPanel(m)}
      ${benchOfferPanel()}
      <div class="actions"><button type="button" class="left" id="btn-add">${esc(t().manageAdd)}</button>
        <button type="button" id="btn-uninstall">${esc(t().manageUninstall)}</button>
        <button type="button" class="primary" id="btn-open-product">${esc(m.server && m.server.running ? t().manageOpen : t().manageStartOpen)}</button></div>
      <div class="msg bad" id="open-error" hidden></div>
    </section>`, { bare: true });
  wireBenchOffer('manage');
  loadFound(m.dir);
  wireServerOnlyManage(m);
  wireFolds();
  document.querySelectorAll('[data-switch]').forEach((b) => b.addEventListener('click', () => switchInstall(b.dataset.switch)));
  $('#btn-add').addEventListener('click', () => { S.view = null; S.step = 1; render(); });
  $('#btn-uninstall').addEventListener('click', () => startRemove([]));
  const iconBtn = $('#btn-icon');
  if (iconBtn) iconBtn.addEventListener('click', async () => {
    iconBtn.disabled = true; iconBtn.textContent = t().iconMaking;
    try {
      const r = await api('manage/launcher', { dir: m.dir });
      S.iconFailed = r.launcher.failed;
      S.manage = await api('manage?dir=' + encodeURIComponent(m.dir));
    } catch (e) { S.iconFailed = [{ path: 'Veritmo', reason: e.message }]; }
    if (S.view === 'manage') manageScreen();
  });
  const openProduct = $('#btn-open-product');
  openProduct.addEventListener('click', async () => {
    // opens the product in a new tab: if the server is not running it is started first (it can take a while)
    openProduct.disabled = true; openProduct.textContent = t().manageOpening;
    try {
      const r = await api('manage/open', { dir: m.dir });
      S.iconFailed = (r.launcher && r.launcher.failed) || [];
      if (!(S.bench && S.bench.running)) { leaveForApp(r.url); return; } // this tab becomes Veritmo: no window of the setup is left behind
      window.open(withLang(r.url), '_blank', 'noopener'); // the tests are running: the setup stays, and Veritmo opens apart
      S.manage = await api('manage?dir=' + encodeURIComponent(m.dir));
    } catch (e) {
      const box = $('#open-error'); box.hidden = false; box.textContent = e.message;
    }
    if (S.view === 'manage') manageScreen();
  });
  document.querySelectorAll('[data-remove]').forEach((b) => b.addEventListener('click', () => startRemove([b.dataset.remove])));
}

// The models that were already in the folder of models (not installed by Veritmo): asked for after the screen is drawn, so that a folder on the network that
// does not answer does not hold the page back.
function foundPanel(f) {
  if (!f || (!f.items.length && !(f.incomplete && f.incomplete.length) && !f.others_count && !f.error)) return '';
  const row = (it, bad) => `<div class="row" data-found="${esc(it.id)}"><div class="grow"><strong>${esc(S.lang === 'en' && it.name_en ? it.name_en : it.name)}</strong>${bad ? ` <span class="badge bad">${esc(t().foundIncomplete)}</span>` : ''}${bad && it.missing ? `<div class="meta mono">${esc(it.missing.join(', '))}</div>` : ''}</div><div class="meta">${gb(it.size_bytes)}</div></div>`;
  const note = (f.note && (f.note[S.lang] || f.note.en)) || '';
  return `<div class="panel" id="found"><h3>${esc(t().foundTitle)}</h3>
      <div class="meta">${esc(t().foundFolder)}: <span class="mono">${esc(f.dir)}</span></div>
      <div class="meta" id="found-note">${esc(note)}</div>
      ${f.items.map((it) => row(it, false)).join('')}
      ${(f.incomplete || []).map((it) => row(it, true)).join('')}
      ${f.incomplete && f.incomplete.length ? `<div class="meta">${esc(t().foundIncompleteWhy)}</div>` : ''}
      ${f.others_count ? `<div class="meta" id="found-others">${esc(t().foundOthers.replace('%N%', f.others_count).replace('%SIZE%', gb(f.others_bytes)))}</div>` : ''}
      ${f.error === 'no_answer' ? `<div class="msg warn" id="found-error">${esc(t().foundPartial)}</div>` : ''}
      ${f.error === 'not_available' ? `<div class="msg warn" id="found-error">${esc(t().foundUnavailable)}</div>` : f.partial && f.error !== 'no_answer' ? `<div class="meta">${esc(t().foundPartial)}</div>` : ''}</div>`;
}

async function loadFound(dir) {
  const slot = $('#found-slot');
  if (!slot) return;
  slot.innerHTML = `<div class="meta" id="found-loading">${esc(t().foundLoading)}</div>`;
  try {
    const r = await api('manage/found?dir=' + encodeURIComponent(dir));
    const again = $('#found-slot'); // the screen may have changed meanwhile
    if (again && S.view === 'manage') again.innerHTML = foundPanel(r.found);
  } catch (e) { const again = $('#found-slot'); if (again) again.innerHTML = ''; }
}

async function startRemove(keys) {
  try {
    const r = await api('remove', { dir: S.manage.dir, keys, dry_run: true });
    S.removal = { keys, plan: r.plan, server: r.server, handOff: r.hand_off || null, withData: false, ignore: false, error: '' };
    S.view = 'remove';
  } catch (e) { S.removal = { keys, plan: null, error: e.message }; S.view = 'remove'; }
  render();
}

function removeScreen() {
  const R = S.removal, p = R.plan;
  if (p) { p.kept = p.kept || []; p.data = p.data || []; p.items = p.items || []; p.files = p.files || []; }
  if (!p) { shell(`<section id="screen-remove"><div class="panel"><div class="msg bad">${esc(R.error)}</div></div><div class="actions"><button type="button" class="left" id="btn-back">${esc(t().removeBack)}</button></div></section>`, { bare: true }); $('#btn-back').addEventListener('click', () => { S.view = 'manage'; render(); }); return; }
  const kept = p.kept.length ? `<div class="panel" id="kept"><h3>${esc(t().removeKept)}</h3>${p.kept.map((k) => `<div class="row"><div class="grow mono">${esc(k.path)}</div><div class="meta">${esc(k.why)}</div></div>`).join('')}</div>` : '';
  const data = p.everything && p.data.length ? `<div class="panel" id="data"><p class="meta">${esc(t().removeData)}</p>
      ${p.data.map((d) => `<div class="row"><div class="grow mono">${esc(d.path)}</div><div class="meta">${gb(d.size)}</div></div>`).join('')}
      <label class="row"><input type="checkbox" id="with-data" ${R.withData ? 'checked' : ''}><span class="grow"><strong>${esc(t().removeDataToo)}</strong>
        ${R.withData ? `<div class="meta bad">${esc(t().removeDataWarn)}</div>` : ''}</span></label></div>` : '';
  const srv = R.server && R.server.running ? serverNote({ server: R.server }) : '';
  shell(`
    <section id="screen-remove">
      <div class="panel"><h2>${esc(t().removeTitle)}</h2>
        ${p.icons && p.icons.length ? `<div id="remove-icons">${esc(t().removeIcons)}</div>` : ''}
        <div>${esc(t().removeWhat)}: <strong>${p.items.length}</strong> · ${p.files.length} ${esc(p.files.length === 1 ? t().manageFile : t().manageFiles)} · ${esc(t().removeFrees)} <strong id="frees">${gb(p.freed_bytes)}</strong></div>
        ${p.items.map((k) => `<div class="meta mono">${esc(k)}</div>`).join('')}
        ${srv}${R.handOff ? `<div class="msg warn" id="handoff-note">${esc(t().handOffNote)}</div>` : ''}${R.error ? `<div class="msg bad" id="remove-error">${esc(R.error)}</div>` : ''}
        ${R.needsIgnore ? `<button type="button" id="btn-ignore">${esc(t().removeIgnore)}</button>` : ''}</div>
      ${kept}${data}
      <div class="actions"><button type="button" class="left" id="btn-back">${esc(t().removeBack)}</button>
        <button type="button" class="primary" id="btn-confirm" ${p.files.length || p.everything ? '' : 'disabled'}>${esc(t().removeConfirm)}</button></div>
    </section>`, { bare: true });
  $('#btn-back').addEventListener('click', () => { S.view = 'manage'; render(); });
  const wd = $('#with-data'); if (wd) wd.addEventListener('change', () => { R.withData = wd.checked; render(); });
  const ig = $('#btn-ignore'); if (ig) ig.addEventListener('click', () => { R.ignore = true; R.needsIgnore = false; R.error = ''; render(); });
  $('#btn-confirm').addEventListener('click', confirmRemove);
}

async function confirmRemove() {
  const R = S.removal;
  const btn = $('#btn-confirm'); btn.disabled = true; btn.textContent = t().removing;
  try {
    const r = await api('remove', { dir: S.manage.dir, keys: R.keys, with_data: R.withData, ignore_server: R.ignore });
    if (r.state === 'scheduled') { await waitForHelper(r.result_path || (R.handOff && R.handOff.result_path), r.result_file); return; }
    R.iconsLeft = r.icons_left || [];
    await loadInstalls();
    S.view = 'removed';
  } catch (e) {
    R.error = e.code === 'served-here' ? t().removeServedHere : e.message; R.needsIgnore = e.code === 'server-running';
  }
  render();
}

// waitForHelper is the end of a removal that stops the server that serves this page: the server is going away, so the page stops calling it and asks the
// helper that removes (it answers on the address the server had, once the server is gone) until it has the result. A refused or missing answer is the server
// that is still there or already gone: it is not an error, it is "not yet".
async function waitForHelper(path, file) {
  S.ended = true; // no more heartbeats or calls to the server that is stopping
  if (!path || !path.startsWith('/') || path.startsWith('//')) path = '/api/install/uninstall/result'; // only an address of this same origin
  const tl = t();
  const paint = (late) => shell(`<section id="screen-removing"><div class="panel"><h2>${esc(tl.waitTitle)}</h2><p>${esc(tl.waitText)}</p>
    ${late && file ? `<p class="meta">${esc(tl.waitLate)} <span class="mono">${esc(file)}</span></p>` : ''}</div></section>`, { bare: true, noExit: true });
  let late = false;
  S.handoff = () => paint(late); // a change of language repaints this, not the screen the removal started from
  S.handoff();
  const started = Date.now();
  for (;;) {
    await new Promise((r) => setTimeout(r, 700));
    let res = null;
    try {
      const r = await fetch(path, { cache: 'no-store' });
      if (r.ok) res = await r.json().catch(() => null);
    } catch (e) { /* the server is down and the helper is not up yet: not yet */ }
    if (res && typeof res === 'object' && 'at' in res) { removedByHelper(res); return; }
    if (!late && Date.now() - started > 60000) { late = true; S.handoff(); }
  }
}

function removedByHelper(res) {
  S.handoff = () => removedByHelper(res);
  const tl = t();
  const text = tl.waitDoneText.replace('{n}', res.removed_files || 0).replace('{size}', gb(res.freed_bytes || 0));
  const kept = (res.kept || []).length ? `<div class="meta">${esc(tl.removeKept)}: ${(res.kept || []).map((k) => `<span class="mono">${esc(k.path)}</span>`).join(', ')}</div>` : '';
  shell(`<section id="screen-removed-handoff"><div class="panel"><h2>${esc(tl.waitDone)}</h2>
    ${res.error ? `<div class="msg bad" id="remove-error">${esc(tl.waitError)} ${esc(res.error)}</div>` : `<p id="removed-text">${esc(text)}</p>`}
    ${kept}<p class="meta">${esc(tl.closedTab)}</p></div></section>`, { bare: true, noExit: true });
}

function removedScreen() {
  const everything = S.removal && S.removal.plan && S.removal.plan.everything;
  shell(`
    <section id="screen-removed"><div class="panel"><h2>${esc(t().removedTitle)}</h2><p>${esc(t().removedText)}</p>${S.removal && S.removal.iconsLeft && S.removal.iconsLeft.length ? `<div class="msg warn" id="icons-left"><div>${esc(t().iconsLeft)}</div>${S.removal.iconsLeft.map((k) => `<div class="meta"><span class="mono">${esc(k.path)}</span> · ${esc(k.why)}</div>`).join('')}</div>` : ''}${everything ? `<p class="meta" id="removed-all">${esc(t().removedAll)}</p>` : ''}${(S.installs || []).length && everything ? `<p class="meta" id="removed-others">${esc(t().othersRemain)}</p>` : ''}</div>
      <div class="actions">${(S.installs || []).length && everything ? `<button type="button" id="btn-others">${esc(t().othersSee)}</button>` : ''}${everything ? `<button type="button" class="primary" id="btn-fresh">${esc(t().manageNewInstall)}</button>` : `<button type="button" class="primary" id="btn-again">${esc(t().manageTitle)}</button>`}</div></section>`, { bare: true });
  const others = $('#btn-others');
  if (others) others.addEventListener('click', () => switchInstall(S.installs[0].dir));
  const fresh = $('#btn-fresh');
  if (fresh) fresh.addEventListener('click', () => { S.manage = null; S.removal = null; S.polled = null; S.job = null; S.view = null; S.step = 1; render(); });
  const again = $('#btn-again');
  if (again) again.addEventListener('click', async () => {
    try { S.manage = await api('manage?dir=' + encodeURIComponent(S.manage.dir)); } catch (e) { /* the list stays as it was */ }
    S.view = S.manage && S.manage.installed ? 'manage' : null; S.step = 1; render();
  });
}

// ---- the optional benchmark: it runs only when the person opens it and starts it -----------------------------------------------------------

function benchOfferPanel() {
  return `<div class="panel" id="bench-offer"><h3>${esc(t().benchOffer)}</h3><p class="meta">${esc(t().benchOfferText)}</p>
    <button type="button" id="btn-bench">${esc(t().benchSee)}</button></div>`;
}

// the report that is exported or copied: the one saved, with the results on screen now (the optional test run after it was saved is in it too)
function exportedReport(b) {
  return Object.assign({}, b.saved, { results: (b.results && b.results.length) ? b.results : b.saved.results });
}

function wireBenchOffer(from) {
  const b = $('#btn-bench');
  if (b) b.addEventListener('click', () => openBench(from));
}

async function openBench(from) {
  S.benchFrom = from;
  // from the end of an install the folder is the one that was installed (the job's), not the one the page read when it opened; only the manage screen has its own
  const dir = from === 'manage' ? ((S.manage && S.manage.dir) || S.choices.dir) : ((S.polled && S.polled.dir) || (S.job && S.job.dir) || S.choices.dir);
  try { S.bench = await api('benchmark?dir=' + encodeURIComponent(dir)); } catch (e) { S.bench = { available: false, tests: [], results: [], error: e.message }; }
  S.view = 'bench';
  render();
  if (S.bench.running) pollBench();
}

async function pollBench() {
  S.benchSeen = S.benchSeen || {};
  while (S.view === 'bench') {
    await new Promise((r) => setTimeout(r, 1000));
    if (S.view !== 'bench') return;
    try { S.bench = await api('benchmark?dir=' + encodeURIComponent(S.bench.dir)); } catch (e) { return; }
    // the whole screen is painted again only when something changed (a test started or ended): a button that is painted again between pressing and
    // releasing is a click that does not happen. Between those moments only the bar, the seconds and the phrase are updated, in place.
    if (benchSig(S.bench) !== S.benchSigNow) render(); else patchLive();
    if (!S.bench.running) return;
  }
}

function benchSig(b) {
  return [b.running, b.current, b.complete, (b.outputs || []).join(','), b.results.map((r) => r.id + ':' + r.status + ':' + r.seconds).join(',')].join('|');
}

// patchLive updates what moves in the card of the test that runs, without painting it again
function patchLive() {
  const b = S.bench, card = document.querySelector('.card.running');
  if (!card || !b.current || !(b.current in (S.benchT || {}))) return;
  const x = b.tests.find((y) => y.id === b.current), secs = Math.floor((Date.now() - S.benchT[b.current]) / 1000);
  const bar = card.querySelector('.bar.live i'); if (bar) bar.style.width = progressOf(secs, x && x.estimate_seconds) + '%';
  const sec = card.querySelector('.secs'); if (sec) sec.textContent = secs + ' s';
  const q = card.querySelector('.quip'); if (q) q.textContent = quip(b.current, secs);
}

// ---- what the page says while a test runs: it can take a minute, so it keeps the person company -------------------------------------------------

const QUIPS = {
  es: {
    picture: ['Convenciendo a los píxeles de que se pongan en fila…', 'Pintando a la velocidad que da la tarjeta (y la fe)…', 'Si sale un gato con seis patas, es arte moderno.', 'El modelo piensa. Tú relájate, que esto no se hace a mano.', 'Quitando ruido, que el ruido no paga alquiler.'],
    motion: ['Pidiéndole a Chrome que anime sin quejarse…', 'Fotograma a fotograma, como en el siglo pasado pero más rápido.', 'Los gráficos en movimiento, sin mover un dedo.', 'ffmpeg está cosiendo imágenes con mucha paciencia…'],
    music: ['Afinando la guitarra virtual…', 'El modelo compone y no cobra derechos de autor.', 'Esto es lo más pesado: ahora sí, un cafecito.', 'Sin cantante, que no queremos pelear por el camerino.', 'Sintetizando… a ver si sale un hit o un tutorial de ascensor.'],
    any: ['Midiendo lo que da de sí tu equipo, con cariño.', 'Nadie ha sido maltratado: solo el ventilador.', 'Esto es opcional y no se envía a ningún sitio.'],
  },
  en: {
    picture: ['Persuading the pixels to line up…', 'Painting at the speed of your graphics card (and faith)…', 'If it comes out with six legs, call it modern art.', 'The model is thinking. You relax, it is not done by hand.', 'Removing noise, because noise does not pay rent.'],
    motion: ['Asking Chrome to animate without complaining…', 'Frame by frame, like the last century but faster.', 'Motion graphics without lifting a finger.', 'ffmpeg is stitching images together, very patiently…'],
    music: ['Tuning the virtual guitar…', 'The model composes and charges no royalties.', 'This is the heavy one: coffee time.', 'No singer, we do not want to fight over the dressing room.', 'Synthesising… a hit or an elevator tutorial, we will see.'],
    any: ['Measuring what your machine can do, with affection.', 'Nobody was harmed: only the fan.', 'This is optional and goes nowhere.'],
  },
};

// quip picks the phrase for a test from the seconds it has been running, one every 6 s, so that the repaint of every second does not change it
function quip(id, seconds) {
  const set = (QUIPS[S.lang] || QUIPS.en);
  const list = (set[id] || []).concat(set.any);
  return list[Math.floor(seconds / 6) % list.length];
}

// progressOf: how far a running test is, by what it is expected to last; it never says 100 until it is done
function progressOf(seconds, estimate) {
  const e = estimate || 60;
  return Math.min(95, Math.round((seconds / e) * 100));
}

// outputOf: the file a test made that is kept, if there is one, with a link to see it, a preview and its button to delete it
function outputOf(b, x) {
  const name = (b.outputs || []).find((n) => n.startsWith(x.id + '.'));
  if (!name) return '';
  const url = withToken('/setup/api/benchmark/file?dir=' + encodeURIComponent(b.dir) + '&name=' + encodeURIComponent(name));
  const ext = name.split('.').pop();
  const preview = ext === 'png' ? `<a href="${url}" target="_blank" rel="noopener"><img class="thumb" src="${url}" alt="${esc(tx(x.title))}"></a>`
    : ext === 'mp3' ? `<audio controls preload="none" src="${url}"></audio>` : `<video controls preload="none" width="260" src="${url}"></video>`;
  return `<div class="output" data-output="${esc(name)}">${preview}
    <div class="meta"><a href="${url}" target="_blank" rel="noopener" data-view="${esc(name)}">${esc(t().benchSee2)}</a> · <button type="button" class="link" data-delete-test="${esc(x.id)}" ${b.running ? 'disabled' : ''}>${esc(t().benchDelete)}</button></div></div>`;
}

// the card of each test: what it is and its state (not done, queued, running, done, failed or cancelled), the engine it is measured with, and its own button
// (Run or Cancel): the tests are run one by one or all together, and stopped one by one or all together
function benchCards(b) {
  const tl = t();
  S.benchT = S.benchT || {}; S.benchSeen = S.benchSeen || {}; S.benchQueue = S.benchQueue || [];
  Object.keys(S.benchT).forEach((k) => { if (k !== b.current) delete S.benchT[k]; });
  if (b.current) { S.benchSeen[b.current] = true; if (!(b.current in S.benchT)) S.benchT[b.current] = Date.now(); }
  const done = {}; b.results.forEach((r) => { done[r.id] = r; });
  const slowest = Math.max(1, ...b.results.filter((r) => r.status === 'ok').map((r) => r.seconds || 0));
  return b.tests.map((x) => {
    const r = done[x.id], title = `<strong>${esc(tx(x.title))}</strong>`;
    if (x.skip) return `<div class="card skipped" data-card="${esc(x.id)}"><div class="ico">–</div><div class="grow">${title}<div class="meta bad">${esc(tx(x.skip))}</div></div></div>`;
    if (b.running && b.current === x.id) {
      const secs = Math.floor((Date.now() - S.benchT[x.id]) / 1000);
      return `<div class="card running" data-card="${esc(x.id)}"><div class="ico spin">◐</div>
        <div class="grow">${title}<div class="bar live"><i style="width:${progressOf(secs, x.estimate_seconds)}%; animation-delay:-${secs}s"></i></div>
        <div class="meta quip">${esc(quip(x.id, secs))}</div></div>
        <div class="side"><span class="meta secs">${secs} s</span><button type="button" data-cancel-test="${esc(x.id)}">${esc(tl.benchCancel)}</button></div></div>`;
    }
    const queued = b.running && S.benchQueue.includes(x.id) && !S.benchSeen[x.id];
    const button = (label) => `<button type="button" data-run-test="${esc(x.id)}" ${b.running ? 'disabled' : ''}>${esc(label)}</button>`;
    if (r && r.status === 'ok') {
      const w = Math.max(4, Math.round(((r.seconds || 0) / slowest) * 100));
      return `<div class="card done ok" data-card="${esc(x.id)}" data-result="${esc(x.id)}"><div class="ico">✓</div>
        <div class="grow">${title}<div class="bar"><i style="width:${w}%"></i></div>
        <div class="meta">${r.engine ? esc(r.engine) : ''}${r.backend ? ' · ' + esc(r.backend) : ''}${r.peak_rss_mb ? ' · RAM ' + gb(r.peak_rss_mb * 2 ** 20) : ''}${r.peak_vram_mb ? ' · VRAM ' + gb(r.peak_vram_mb * 2 ** 20) : ''}</div>
        ${r.phases && r.phases.length ? `<div class="meta phases">${r.phases.map((ph) => esc(ph.name) + ' ' + ph.seconds.toFixed(1) + ' s').join(' · ')}</div>` : ''}
        ${outputOf(b, x)}${engineChooser(x, b.running)}</div>
        <div class="side"><span class="meta">${r.seconds.toFixed(1)} s</span>${button(tl.benchRepeat)}</div></div>`;
    }
    if (r) { // failed, timed out or cancelled
      return `<div class="card done ko" data-card="${esc(x.id)}" data-result="${esc(x.id)}"><div class="ico">✕</div>
        <div class="grow">${title}<div class="meta">${esc(tl.st[r.status] || r.status)}${r.reason ? ' · ' + esc(r.reason) : ''}</div>${outputOf(b, x)}${engineChooser(x, b.running)}</div>
        <div class="side">${button(tl.benchRetry)}</div></div>`;
    }
    return `<div class="card ${queued ? 'waiting' : 'idle'}" data-card="${esc(x.id)}" data-test="${esc(x.id)}"><div class="ico">○</div>
      <div class="grow">${title}<div class="meta">${esc(tx(x.what))}</div>${outputOf(b, x)}${engineChooser(x, b.running)}</div>
      <div class="side"><span class="meta">${queued ? esc(tl.benchWaiting) : '~' + (x.estimate_seconds >= 60 ? Math.round(x.estimate_seconds / 60) + ' min' : x.estimate_seconds + ' s')}</span>${button(tl.benchRun)}</div></div>`;
  }).join('');
}

// engineChooser: the models a test can be measured with that are installed. With one there is nothing to choose and it is just said; the choice is kept in
// S.benchEngines and sent when the test starts.
function engineChooser(x, locked) {
  const list = x.engines || [];
  if (!list.length) return '';
  S.benchEngines = S.benchEngines || {};
  const chosen = S.benchEngines[x.id] || x.engine || (list[0] && list[0].id);
  if (list.length === 1) return `<div class="meta engine" data-engine-of="${esc(x.id)}">${esc(t().benchEngine)}: ${esc(list[0].name)}</div>`;
  return `<label class="meta engine">${esc(t().benchEngine)}: <select data-engine="${esc(x.id)}" ${locked ? 'disabled' : ''}>${list.map((e) =>
    `<option value="${esc(e.id)}" ${e.id === chosen ? 'selected' : ''}>${esc(e.name)} · ~${e.estimate_seconds >= 60 ? Math.round(e.estimate_seconds / 60) + ' min' : e.estimate_seconds + ' s'}</option>`).join('')}</select></label>`;
}

// the report is exported when there is a good result of every test that can run here, however many runs they took
function exportPanel(b) {
  const tl = t();
  const missing = b.missing || [];
  const runnable = b.tests.filter((x) => !x.skip && !x.optional), got = runnable.length - missing.length;
  const names = missing.map((id) => { const x = b.tests.find((y) => y.id === id); return x ? tx(x.title) : id; });
  const status = b.complete ? tl.benchReady : `${tl.benchMissing} ${names.join(' · ')}`;
  return `<div class="panel" id="bench-export"><h3>${esc(tl.benchExport)}</h3>
    <div class="bar"><i style="width:${runnable.length ? Math.round((got / runnable.length) * 100) : 0}%"></i></div>
    <p class="meta" id="export-status">${got}/${runnable.length} · ${esc(status)}</p>
    ${b.complete && b.saved ? `<p class="meta">${esc(tl.benchSaved)}<br><span class="mono">${esc(b.dir)}/reports/</span></p>` : ''}
    <p class="meta" id="export-note">${esc(tl.benchExportNote)}</p>
    <div class="btn-row"><button type="button" id="btn-download" ${b.complete ? '' : 'disabled'}>${esc(tl.benchDownload)}</button><button type="button" id="btn-copy" ${b.complete ? '' : 'disabled'}>${esc(tl.benchCopy)}</button><button type="button" id="btn-send" ${b.complete ? '' : 'disabled'}>${esc(tl.benchSend)}</button>
    <button type="button" id="btn-delete-all" class="danger" ${b.running || !((b.outputs || []).length || b.saved || b.results.length) ? 'disabled' : ''}>${esc(S.benchArm ? tl.benchDeleteAllSure : tl.benchDeleteAll)}</button></div>
    <p class="meta">${esc(tl.benchDeleteNote)}</p><p class="meta" id="send-note">${esc(tl.benchSendNote)}</p></div>`;
}

async function startBench(tests) {
  const b = S.bench;
  S.benchQueue = tests.length ? tests : b.tests.filter((x) => !x.skip && !x.optional).map((x) => x.id);
  S.benchSeen = {}; S.benchT = {};
  try { await api('benchmark/start', { dir: b.dir, tests, engines: S.benchEngines || {} }); S.bench = await api('benchmark?dir=' + encodeURIComponent(b.dir)); } catch (e) { S.bench.error = e.message; }
  render(); pollBench();
}

function benchScreen() {
  const b = S.bench, running = b.running, tl = t();
  const runnable = b.tests.filter((x) => !x.skip && !x.optional);
  const total = runnable.reduce((n, x) => { const e = (x.engines || []).find((y) => y.id === ((S.benchEngines || {})[x.id] || x.engine)); return n + (e ? e.estimate_seconds : x.estimate_seconds); }, 0);
  S.benchSigNow = benchSig(b);
  shell(`
    <section id="screen-bench">
      <div class="panel"><h2>${esc(tl.benchTitle)}</h2><p class="meta" id="bench-note">${esc(tl.benchNote)}</p>
        ${b.available ? `<div id="bench-live">${benchCards(b)}</div>
          ${runnable.length ? `<div class="meta" id="bench-total">${esc(tl.benchWould)} ${esc(fmtEta(total))}</div>` : `<div class="meta">${esc(tl.benchNone)}</div>`}` : `<div class="msg bad">${esc(b.error || '')}</div>`}
        ${b.cancelled ? `<div class="msg warn">${esc(tl.benchCancelled)}</div>` : ''}</div>
      ${b.available ? exportPanel(b) : ''}
      <div class="actions"><button type="button" class="left" id="btn-back" ${running ? 'disabled' : ''}>${esc(tl.benchBack)}</button>
        ${running ? `<button type="button" id="btn-bench-cancel">${esc(tl.benchCancelAll)}</button>`
          : `<button type="button" class="primary" id="btn-bench-start" ${runnable.length ? '' : 'disabled'}>${esc(tl.benchStart)}</button>`}</div>
    </section>`, { bare: true });
  $('#btn-back').addEventListener('click', () => {
    // back to where the tests were opened from; a page with no install of its own on screen (it was reloaded) goes back to what is installed
    const noInstallScreen = !(S.polled && (S.polled.items || []).length);
    if (S.benchFrom === 'manage' || (noInstallScreen && S.manage && S.manage.installed)) S.view = 'manage';
    else { S.view = null; S.step = 4; }
    render();
  });
  document.querySelectorAll('select[data-engine]').forEach((sel) => sel.addEventListener('change', () => {
    S.benchEngines = S.benchEngines || {}; S.benchEngines[sel.dataset.engine] = sel.value;
    render(); // the estimate of that test and the total follow the choice
  }));
  document.querySelectorAll('[data-run-test]').forEach((btn) => btn.addEventListener('click', () => startBench([btn.dataset.runTest])));
  document.querySelectorAll('[data-cancel-test]').forEach((btn) => btn.addEventListener('click', async () => {
    btn.disabled = true;
    try { await api('benchmark/cancel', { test: btn.dataset.cancelTest }); } catch (e) { /* it is polled anyway */ }
  }));
  const start = $('#btn-bench-start');
  if (start) start.addEventListener('click', () => { start.disabled = true; startBench([]); });
  const cancel = $('#btn-bench-cancel');
  if (cancel) cancel.addEventListener('click', async () => { cancel.disabled = true; try { await api('benchmark/cancel', {}); } catch (e) { /* it is polled anyway */ } });
  document.querySelectorAll('[data-delete-test]').forEach((btn) => btn.addEventListener('click', async () => {
    btn.disabled = true;
    try { await api('benchmark/delete', { dir: b.dir, test: btn.dataset.deleteTest }); S.bench = await api('benchmark?dir=' + encodeURIComponent(b.dir)); } catch (e) { S.bench.error = e.message; }
    render();
  }));
  const delAll = $('#btn-delete-all');
  if (delAll) delAll.addEventListener('click', async () => {
    // two steps, no browser dialog: the first press asks, the second one (within 4 s) does it
    if (!S.benchArm) { S.benchArm = true; render(); setTimeout(() => { if (S.benchArm) { S.benchArm = false; if (S.view === 'bench') render(); } }, 4000); return; }
    S.benchArm = false; delAll.disabled = true;
    try { await api('benchmark/delete', { dir: b.dir }); S.bench = await api('benchmark?dir=' + encodeURIComponent(b.dir)); } catch (e) { S.bench.error = e.message; }
    render();
  });
  const dl = $('#btn-download');
  if (dl && b.saved) dl.addEventListener('click', () => {
    // a file made here from the report that is on screen: nothing is sent anywhere
    const m = (b.saved.machine && b.saved.machine.machine) || {};
    const name = ['veritmo-benchmark', m.os, m.arch, (b.saved.at || '').slice(0, 10)].filter(Boolean).join('-').replace(/[^A-Za-z0-9._-]+/g, '_') + '.json';
    const text = JSON.stringify(exportedReport(b), null, 2);
    if (inApp()) { // the system's save dialog: a window of the app cannot download a file by itself
      desktopCall('saveFile', { name, data: btoa(unescape(encodeURIComponent(text))) }).then((r) => {
        if (r.error || r.cancelled) { if (r.error) dl.textContent = r.error; return; }
        const was = dl.textContent; dl.textContent = t().savedOk; setTimeout(() => { dl.textContent = was; }, 2500);
      });
      return;
    }
    const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }));
    const a = document.createElement('a'); a.href = url; a.download = name; document.body.appendChild(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  });
  const send = $('#btn-send');
  // opens the machine-report form of the public repository (the same address `veritmo machine` gives): the person attaches the file; nothing is uploaded from here
  if (send) send.addEventListener('click', () => { window.open(MACHINE_REPORT_URL, '_blank', 'noopener'); });
  const copy = $('#btn-copy');
  if (copy && b.saved) copy.addEventListener('click', async () => {
    try { await navigator.clipboard.writeText(JSON.stringify(exportedReport(b), null, 2)); copy.textContent = tl.benchCopied; } catch (e) { copy.textContent = e.message; }
  });
}

// what an item is doing, in words (never "downloading" for something that is not a download): by its step, or by its phase when it has none.
// the whole file is in and the item is still on the download: what takes the time now is the check of the file
const wholeButChecking = (it) => it.phase === 'download' && (!it.step || it.step === 'download') && it.total > 0 && (it.done || 0) >= it.total;
// what an item is called for the person (the server says it); its key only when the server did not
const nameOf = (it) => (it.title && tx(it.title)) || it.item || it.key;
function doingOf(it) {
  const tl = t(), st = tl.doing;
  let step = it.step || ({ waiting: 'waiting', download: 'prepare', verify: 'verify', unpack: 'unpack', done: 'done', skipped: 'skipped', failed: 'failed' }[it.phase] || 'prepare');
  if (wholeButChecking(it)) step = 'verify'; // the last byte is in and the check has not been announced yet: say so rather than sit at 100 %
  const sizes = it.total ? ` ${gb(it.done || 0)} ${tl.of} ${gb(it.total)}${it.rate ? ' · ' + Math.max(1, Math.round(it.rate / 1048576)) + ' MB/s' : ''}` : '';
  const named = (it.note && (step === 'package' || step === 'store' || step === 'move')) ? ` ${it.note}` : '';
  const detail = (step === 'retry' || step === 'failed' || step === 'skipped') && it.note ? ` — ${it.note}` : '';
  return `${st[step] || it.phase}${step === 'download' ? sizes : named}${detail}`;
}

// a bar with a number only where there is a number to give (a download); what is being checked or unpacked has no figure, so its bar moves instead of
// going back to nothing
function barOf(it) {
  const finished = it.phase === 'done' || it.phase === 'skipped';
  if (finished) return '<div class="bar"><i style="width:100%"></i></div>';
  if (it.phase === 'waiting') return '<div class="bar"><i style="width:0"></i></div>';
  if (it.phase === 'failed') return '<div class="bar bad"><i style="width:100%"></i></div>';
  if (it.step === 'download' && it.total && !wholeButChecking(it)) return `<div class="bar"><i style="width:${Math.min(100, Math.round(((it.done || 0) / it.total) * 100))}%"></i></div>`;
  return '<div class="bar indeterminate"><i></i></div>';
}

// the line on top: the whole install (what came in of what is to be downloaded, the items finished) and what is being done now
function overallPanel(p) {
  const tl = t(), e = p.estimate;
  const active = (p.items || []).filter((it) => !['waiting', 'done', 'skipped', 'failed'].includes(it.phase));
  const now = active.length ? `<div class="meta" id="now"><strong>${esc(tl.now)}</strong> ${active.map((it) => `${esc(nameOf(it))}: ${esc(doingOf(it))}`).join(' · ')}</div>` : '';
  if (!e || !(e.total_bytes > 0)) return now ? `<div class="overall">${now}</div>` : '';
  const pct = Math.min(100, Math.round((e.downloaded_bytes / e.total_bytes) * 100));
  return `<div class="overall" id="overall"><div class="meta"><strong>${esc(tl.overall)}</strong> ${gb(e.downloaded_bytes)} ${esc(tl.of)} ${gb(e.total_bytes)} · ${e.items_done} ${esc(tl.of)} ${e.items_total} ${esc(tl.itemsDone)}</div>
    <div class="bar"><i style="width:${pct}%"></i></div>${now}</div>`;
}

// the files of a model that brings several, folded under it: closed until the item starts, then open with the size and the progress of each one
function filesOf(it) {
  const files = it.files || [];
  if (files.length < 2) return '';
  const tl = t(), active = !['waiting', 'done', 'skipped'].includes(it.phase);
  const rows = files.map((f) => {
    const pct = f.total ? Math.min(100, Math.round(((f.done || 0) / f.total) * 100)) : (f.state === 'done' ? 100 : 0);
    const size = f.total ? (f.state === 'downloading' ? `${gb(f.done || 0)} ${tl.of} ${gb(f.total)}` : gb(f.total)) : '';
    const bar = f.state === 'downloading' && !f.total ? '<div class="bar indeterminate"><i></i></div>' : `<div class="bar"><i style="width:${pct}%"></i></div>`;
    return `<div class="file-row" data-file="${esc(f.name)}"><span class="mono">${esc(f.name)}</span><span class="meta">${esc(size)}${f.state === 'done' ? ' ✓' : f.total ? ' · ' + pct + ' %' : ''}</span>${bar}</div>`;
  }).join('');
  const done = files.filter((f) => f.state === 'done').length;
  const g = 'files:' + it.item;
  return `<details class="files" data-group="${esc(g)}" ${groupOpen(g, active) ? 'open' : ''}><summary class="meta">${files.length} ${esc(tl.filesWord)} · ${done}/${files.length}</summary>${rows}</details>`;
}

// leaveForApp ends the setup and takes this tab to Veritmo (the page of the setup has nothing left to do once Veritmo is open).
async function leaveForApp(url) {
  try { await api('close', {}); } catch (e) { /* the server may already be gone */ }
  // inside the desktop app (`veritmo setup --for-app`) there is no address to go to: the app has been told and starts Veritmo in this same window
  $('#app').innerHTML = `<div class="panel" id="opened-closed"><h1>${esc(t().done)}</h1><p>${esc(t().openedClosed)}</p>${url ? `<p><a href="${esc(url)}">${esc(url)}</a></p>` : ''}</div>`;
  S.ended = true;
  if (url) goToApp(url);
}

// goToApp takes this tab to Veritmo (a function of its own so that a test can stand in for it)
function goToApp(url) { location.assign(withLang(url)); }
// the language this page is in goes with the address (the panel reads `?lang=` when the person has not chosen one there): opening it from here does not change it back
function withLang(url) {
  try { const u = new URL(url, location.href); if (!u.searchParams.has('lang')) u.searchParams.set('lang', S.lang); return u.toString(); } catch (e) { return url; }
}

// a program of the install that is on the disk and does not start: what the system said, the library it lacks, the package that brings it and what to type
function startProblemBox(pr) {
  const tl = t();
  return `<div class="msg warn start-problem" data-start-problem="${esc(pr.program)}"><strong>${esc(tl.startProblem.replace('%PROGRAM%', pr.program))}</strong> ${esc(tl.startNoReinstall)}
    <div class="meta">${esc(pr.problem)}</div>
    ${pr.libs && pr.libs.length ? `<div class="meta">${esc(tl.startLacks)} <span class="mono">${esc(pr.libs.join(', '))}</span>${pr.packages && pr.packages.length ? ` · ${esc(tl.startPackage)} <span class="mono">${esc(pr.packages.join(', '))}</span>` : ''}</div>` : ''}
    ${pr.command ? `<div class="meta">${esc(tl.startCommand)} <span class="mono">${esc(pr.command)}</span></div>` : ''}</div>`;
}

// the server of the install is already running: this page is served by it, or the management screen saw it answer
function serverRunning() { return !!(S.machine && S.machine.embedded) || !!(S.manage && S.manage.server && S.manage.server.running); }

function installScreen() {
  const p = S.polled || { state: 'running', items: [] };
  const isDone = (it) => it.phase === 'done' || it.phase === 'skipped';
  const rows = folds(p.items, (it) => it.item, (it) => {
    const pct = it.step === 'download' && it.total ? Math.round(((it.done || 0) / it.total) * 100) + ' %' : '';
    return `<div class="step-row" data-item="${esc(it.item)}"><div><strong>${esc(nameOf(it))}</strong><div class="meta doing">${esc(doingOf(it))}</div></div>
      <div class="meta">${esc(pct)}</div>${barOf(it)}${filesOf(it)}</div>`;
  }, (items) => `${items.filter(isDone).length}/${items.length} ${t().groupDone}`, (items) => items.some((it) => !isDone(it)));
  const finished = p.state === 'done';
  const problems = finished && p.problems ? p.problems : [];
  shell(`
    <section id="screen-install">
      <div class="panel"><h2>${esc(finished ? (problems.length ? t().doneWithProblems : t().done) : p.state === 'cancelled' ? t().jobCancelled : t().installing)}</h2>${p.state === 'running' ? overallPanel(p) : ''}${etaLine(p)}${rows || '<div class="meta">…</div>'}
        ${p.state === 'cancelled' ? `<div class="msg warn" id="cancelled">${esc(t().jobCancelledText)}</div>` : ''}
        ${p.state === 'failed' ? `<div class="msg bad" id="failure"><strong>${esc(t().failed)}:</strong> ${esc(p.error)}${p.elsewhere ? `<div class="meta">${esc(t().elsewhere)}</div>` : ''}</div>` : ''}
        ${problems.map(startProblemBox).join('')}
        ${p.url ? `<div class="msg ok">${esc(t().opened)} <a href="${esc(p.url)}" target="_blank" rel="noopener">${esc(p.url)}</a></div>` : ''}
        ${finished && !p.url ? `<div class="msg" id="finish-hint">${esc(serverRunning() ? t().finishHintRunning : S.machine.desktop === false ? t().finishHintNoDesktop : t().finishHint)}</div>` : ''}
        ${finished && p.server_only ? `<div class="msg ok" id="server-only-done">${esc(t().serverOnlyDone)}</div>` : ''}</div>
      ${p.where ? wherePanel(S.machine.embedded ? Object.assign({}, p.where, { url: location.origin + '/' }) : p.where, p.launcher && p.launcher.icons, p.launcher && p.launcher.failed, S.machine.desktop !== false) : ''}
      ${finished ? benchOfferPanel() : ''}
      <div class="actions">
        ${p.state === 'running' ? `<div class="left">${cancelControls()}</div>` : ''}
        ${p.state === 'failed' || p.state === 'cancelled' ? `<button type="button" class="left" id="btn-back">${esc(t().back)}</button><button type="button" class="primary" id="btn-retry">${esc(t().retry)}</button>` : ''}
        ${finished && !p.url ? `<button type="button" class="primary" id="btn-open">${esc(t().open)}</button>` : ''}
      </div>
    </section>`);
  const back = $('#btn-back'); if (back) back.addEventListener('click', () => { S.step = 3; render(); });
  wireCancel();
  wireBenchOffer('install');
  wireFolds();
  const retry = $('#btn-retry'); if (retry) retry.addEventListener('click', startInstall);
  const open = $('#btn-open');
  if (open) open.addEventListener('click', async () => {
    open.disabled = true; open.textContent = t().opening;
    try { const r = await api('finish', {}); S.polled.url = r.url; S.polled.launcher = r.launcher || null; S.polled.where = r.where || null;
      // Veritmo runs on its own: the setup has nothing left to do, so it ends (unless the tests are running, which it would cut). Then Veritmo opens in this very
      // tab, so no window of the setup is left behind; while the tests run the setup stays and Veritmo opens in a new tab.
      if (S.bench && S.bench.running) window.open(withLang(r.url), '_blank', 'noopener');
      else { await leaveForApp(r.url); return; }
    } catch (e) { S.polled.error = e.message; S.polled.state = 'failed'; }
    installScreen();
  });
}

// ---- the install that runs, seen and stopped from any screen --------------------------------------------------------------------------------

// cancelControls: the button that cancels the running install; it opens the dialog that asks what to do with what is already there (see cancelDialog).
function cancelControls() {
  const tl = t();
  if (S.cancelling) return `<span class="meta" id="job-cancelling">${esc(tl.jobCancelling)}</span>`;
  return `<button type="button" data-job-cancel>${esc(tl.jobCancel)}</button>`;
}

// wireCancel connects the button of cancelControls in what is on screen.
function wireCancel() {
  document.querySelectorAll('[data-job-cancel]').forEach((b) => b.addEventListener('click', cancelDialog));
}

// the banner: while an install runs it is on every screen but the install's own, with the way to see it and to stop it
function paintBanner() {
  const el = $('#job-banner');
  if (!el) return;
  const j = S.job, onInstall = S.step === 4 && !S.view;
  const show = j && j.state === 'running' && !onInstall;
  const sig = show ? [S.lang, S.cancelling, j.dir].join('|') : '';
  if (el.dataset.sig === sig) return;
  el.dataset.sig = sig;
  el.hidden = !show;
  if (!show) { el.innerHTML = ''; return; }
  const tl = t();
  el.innerHTML = `<div class="msg warn" role="status"><strong>${esc(tl.jobRunning)}</strong>${j.dir ? ` <span class="mono dim">${esc(j.dir)}</span>` : ''}
    <div class="actions"><button type="button" data-job-see>${esc(tl.jobSee)}</button> ${cancelControls()}</div></div>`;
  el.querySelector('[data-job-see]').addEventListener('click', () => { S.view = ''; S.step = 4; S.polled = { state: 'running', items: [], error: '' }; render(); poll(); });
  wireCancel();
}

// watchJob asks the server about the install every two seconds while there is one (and once more when called), so that any screen knows.
let watching = false;
async function watchJob() {
  if (watching) return;
  watching = true;
  try {
    for (;;) {
      let p = null;
      try { p = await api('progress'); } catch (e) { break; }
      S.job = p;
      if (p.state !== 'running') S.cancelling = false;
      paintBanner();
      if (p.state !== 'running') break;
      await new Promise((r) => setTimeout(r, 2000));
    }
  } finally { watching = false; }
}

function render() {
  document.title = t().title;
  if (!S.machine) return;
  if (S.handoff) { S.handoff(); return; }
  if (S.view === 'manage') manageScreen();
  else if (S.view === 'remove') removeScreen();
  else if (S.view === 'removed') removedScreen();
  else if (S.view === 'bench') benchScreen();
  else if (S.step === 1) machineScreen();
  else if (S.step === 2) howScreen();
  else if (S.step === 3) { whatScreen(); anchorScroll(); }
  else installScreen();
  paintBanner();
}

async function main() {
  const q = new URLSearchParams(location.search);
  // something is on the screen from the first moment: the machine is read by the server, and that can take a while
  S.lang = (q.get('lang') || (navigator.language || 'en').slice(0, 2)) === 'es' ? 'es' : 'en';
  loadingScreen('screen-loading', t().loadMachine, 2);
  try { S.machine = await api('machine'); } catch (e) { $('#app').textContent = 'The setup could not read your machine: ' + e.message; return; }
  const want = q.get('lang') || S.machine.lang || (navigator.language || 'en').slice(0, 2);
  S.lang = want === 'es' ? 'es' : 'en';
  document.documentElement.lang = S.lang;
  S.choices.dir = S.machine.dir;
  // a folder that already holds an install (it has a record of what was installed) opens on what is there, not on the wizard; ?wizard=1 forces the wizard
  const progressP = api('progress').catch(() => null); // asked now, read below: the three answers do not wait for each other
  const manageP = api('manage?dir=' + encodeURIComponent(S.choices.dir)).catch(() => null);
  await loadInstalls();
  S.manage = await manageP;
  // the folder the page opened on holds nothing but another folder does: it opens on that one
  if (!(S.manage && S.manage.installed) && S.installs.length && !q.get('wizard')) {
    try { S.manage = await api('manage?dir=' + encodeURIComponent(S.installs[0].dir)); S.choices.dir = S.installs[0].dir; } catch (e) { /* the wizard then */ }
  }
  if (S.manage && S.manage.installed && !q.get('wizard')) S.view = 'manage';
  // /setup/#feature=<id>: the page opens on what to install with that feature chosen (the link of «this model needs a program»)
  const fa = /^#feature=([\w.-]+)$/.exec(location.hash);
  if (fa) { S.choices.features = [fa[1]]; S.featuresSeeded = true; S.anchorFeature = fa[1]; S.view = ''; S.step = 3; }
  S.openOnRemoval = q.get('view') === 'uninstall' && !!(S.manage && S.manage.installed); // the Uninstall button of Windows' list of apps
  if (!$('#job-banner')) { const b = document.createElement('div'); b.id = 'job-banner'; b.hidden = true; $('#app').before(b); }
  // an install that is running (started from another page of this setup) is what this page opens on, whatever the folder holds
  try {
    const j = await progressP;
    if (!j) throw new Error('no install to show');
    if (j.state === 'running') {
      S.job = j; S.polled = j; S.step = 4; S.view = '';
      if (j.dir) S.choices.dir = j.dir;
    } else if (j.state === 'done' && (j.items || []).length && !(S.manage && S.manage.installed)) {
      // the install ended and this page was reloaded: it shows how it ended (with the offer of the tests), not the wizard from the start
      S.job = j; S.polled = j; S.step = 4; S.view = '';
      if (j.dir) S.choices.dir = j.dir;
    }
  } catch (e) { /* no install to show */ }
  if (!S.view && S.step === 1) prefetchPlan(); // the plan is made while the person reads the first page
  stopLoading();
  render();
  if (S.openOnRemoval && !(S.polled && S.polled.state === 'running')) startRemove([]); // straight to what would go, for everything
  if (S.polled && S.polled.state === 'running') poll();
  watchJob();
}
// the page says it is open: with no word from it for a minute (the tab was closed) and nothing installing, `veritmo setup` ends by itself
setInterval(() => { if (!S.ended) api('heartbeat', {}).catch(() => {}); }, 10000);
document.addEventListener('visibilitychange', () => { if (!document.hidden && !S.ended) api('heartbeat', {}).catch(() => {}); });
main();
