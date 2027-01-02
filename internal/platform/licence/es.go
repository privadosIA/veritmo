package licence

// es.go: what a licence with conditions says in Spanish, apart from the summary the catalog may already have: its summary, its territory, its policy and how to ask the
// licensor for permission. The English of licence.go is what counts and the licensors' own words are summarised in it; this is the same thing for a person who reads
// Spanish. It is the ONLY place the Spanish is written: every Terms that Veritmo describes a licence with (the install page, GET /api/assets/catalog, the engines of the
// 3D library, the songs) carries it in summary_es, territory_es, policy_es and request_es, because the Terms of each licence are made with withSpanish. A licence
// with no entry here, or a part of it with none, has the English only: a client shows the English, never an empty line.

// ES is the Spanish of the parts of a licence a client shows.
type ES struct {
	Summary, Territory, Policy, Request string
}

// Spanish gives the Spanish of a licence by its id.
func Spanish(id string) (ES, bool) {
	es, ok := spanish[id]
	return es, ok
}

// withSpanish gives the Terms of a licence their Spanish. What the table has for a part wins over what was there (the Spanish line of a catalog entry is the fallback).
func withSpanish(t Terms) Terms {
	es, ok := spanish[t.ID]
	if !ok {
		return t
	}
	if es.Summary != "" {
		t.SummaryES = es.Summary
	}
	t.TerritoryES, t.PolicyES, t.RequestES = es.Territory, es.Policy, es.Request
	return t
}

var spanish = map[string]ES{
	MiniMaxH3Community: {
		Summary:   "Uso libre, también comercial mientras los ingresos anuales sean menores de 20 millones de dólares (por encima hace falta la autorización escrita de MiniMax), mostrando «MiniMax H3» en un producto comercial y sin usar nunca el modelo ni lo que genera para mejorar otro modelo de IA.",
		Territory: "Con licencia solo para el Territorio Aplicable: todo el mundo salvo la Unión Europea, el Reino Unido, la República de Corea y los Estados Unidos de América. Usar el modelo o lo que genera en esos lugares no está autorizado salvo que MiniMax te dé una licencia.",
		Policy:    "Su Política de Uso Aceptable (Anexo A) prohíbe, entre otras cosas, el uso ilícito, dañino o engañoso, explotar a menores, suplantar a una persona sin su consentimiento, publicar contenido generado por máquina sin decirlo, saltarse las salvaguardas y el uso militar. Quien dé acceso al modelo a otros debe obligarlos a condiciones al menos igual de protectoras y mantener salvaguardas y una vía para denunciar abusos (la de Veritmo: la plantilla de incidencia «Report misuse» y el apartado «Reporting misuse» de su SECURITY.md).",
		Request:   "Quien esté en la Unión Europea, el Reino Unido, Corea del Sur o los Estados Unidos y quiera usarlo puede pedirle una licencia a MiniMax con su formulario: " + MiniMaxH3RequestURL + " (la propia licencia los invita a contactar con MiniMax).",
	},
	Krea2Community: {
		Summary:   "Gratis para uso personal y para uso comercial solo mientras los ingresos anuales tuyos y de tus afiliadas sean menores de 1 millón de dólares (por encima, una licencia de empresa de Krea). Quien lo despliega debe filtrar el contenido prohibido, dañino o ilícito (4.2); Krea puede terminar la licencia con 30 días de aviso y tú la indemnizas.",
		Territory: "No se excluye ningún lugar, pero hay que cumplir la ley de control de exportaciones y sanciones: no se usa desde lugares sancionados por completo ni por partes de las listas.",
		Policy:    "Su Política de Uso Aceptable se aplica al modelo, a sus derivados y a las imágenes: nada de material de abuso sexual infantil, ni imágenes íntimas sin consentimiento ni deepfakes de personas reales, ni suplantación ilícita ni interferencia en elecciones, ni vulnerar derechos ajenos, ni uso militar o de vigilancia masiva, ni fraude, difamación, acoso o contenido «ilícito, obsceno u objetable», ni saltarse medidas de seguridad, procedencia o marcas de agua, ni hacer pasar imágenes por obra humana; hay que decir que son de IA donde la ley lo exija. Veritmo no usa Krea 2 para imágenes marcadas como para adultos.",
	},
	FluxDevNonCommercial: {
		Summary:   "El modelo es solo para uso no comercial (no lo es ningún uso que dé ingresos ni el que interactúa directamente con usuarios finales); lo que genera puede usarse para cualquier fin, pero no para entrenar ni destilar un modelo que compita con FLUX.1. El uso comercial necesita una licencia de Black Forest Labs (Qwen-Image-Edit es Apache-2.0).",
		Territory: "No se usa ni se descarga desde una jurisdicción sancionada por completo ni por una parte de las listas, ni ocultando tu ubicación con un proxy.",
		Policy:    "Su lista de usos aceptables prohíbe el uso militar y de vigilancia, el tratamiento biométrico, vulnerar derechos, el contenido ilícito, el material de abuso sexual infantil y las imágenes íntimas sin consentimiento; lo generado debe filtrarse o revisarse por si es ilícito o infractor antes de compartirlo, y el contenido de IA debe indicarse donde la ley lo exija.",
	},
	FluxNonCommercial: {
		Summary:   "El modelo y lo que se construye sobre él (derivados, ajustes finos) son solo para uso no comercial: ningún uso que dé ingresos, ninguno en interacción directa con usuarios finales, ningún pago de ningún tipo que surja de él (alquilar el servicio de un ajuste fino no lo hace comercial); también prohíbe usar los datos que produce el modelo con fines comerciales o de producción. Lo que genera no puede usarse para entrenar un modelo que compita con FLUX. El uso comercial necesita una licencia de Black Forest Labs.",
		Territory: "No se usa ni se descarga desde una jurisdicción sancionada por completo ni por una parte de las listas, ni ocultando tu ubicación con un proxy.",
		Policy:    "Quien lo use debe filtrar el contenido o revisar lo generado por si es ilícito o infractor antes de compartirlo, e indicar el contenido de IA donde la ley lo exija. Prohibido: el uso militar y de vigilancia, el tratamiento biométrico, vulnerar derechos ajenos (imagen, réplicas digitales), el fraude, el material de abuso sexual infantil y las imágenes íntimas sin consentimiento; su política de uso también prohíbe mostrar a una persona real de forma sexual sin su consentimiento verificado.",
	},
	NvidiaOpenModel: {
		Summary: "El uso comercial está permitido y NVIDIA no reclama nada sobre lo que sale, de lo que respondes tú. Quien pase el modelo a otros entrega este acuerdo y su atribución. Saltarse una salvaguarda del modelo termina los derechos.",
		Policy:  "Su uso debe ser coherente con las condiciones de IA confiable de NVIDIA: nada ilícito, ni vigilancia ni biometría ilegales, ni acoso ni engaño.",
	},
	Llama3Community: {
		Summary: "«Built with Meta Llama 3». Uso libre, también comercial, por debajo de 700 millones de usuarios al mes. Un producto que lo use dice «Built with Meta Llama 3»; ni el modelo ni lo que da pueden usarse para mejorar otro modelo de lenguaje grande.",
		Policy:  "Su Política de Uso Aceptable prohíbe, entre otras cosas, el uso ilícito o violento, dañar a menores, el acoso, el uso militar y las armas, el engaño y decir que sus resultados los ha hecho una persona.",
	},
	StabilityCommunity: {
		Summary: "Gratis para investigación y uso no comercial, y para uso comercial de personas y organizaciones con ingresos anuales menores de 1 millón de dólares, que se registren en Stability AI; por encima, una licencia de Stability AI. Se pide atribución, y los pesos necesitan una cuenta de Hugging Face que la haya aceptado.",
	},
	AceMusicFlashCommunity: {
		Summary: "Uso libre, también comercial, hasta que los ingresos anuales tuyos y de tus afiliadas pasen de 500.000 dólares (entonces avisa a ACE Music en 30 días y consigue una licencia escrita en 90). Ofrecerlo a otros como servicio de generación de música (una API, o una web o app hecha sobre todo para crear música con lo que la gente le da) necesita una licencia escrita de ACE Music sean cuales sean tus ingresos; la música hecha dentro de un producto cuyo fin principal es otro, o el trabajo terminado entregado a un cliente, no. Un producto que lo use muestra el texto «ACE Music» enlazado a https://acemusic.ai. No uses nunca el modelo ni lo que genera para entrenar otro modelo de IA.",
		Policy:  "Su Política de Uso Aceptable (Anexo A, revisada el 2026-12-08) prohíbe imitar a un cantante o artista real e identificable sin su consentimiento, presentar un resultado como obra de una persona real, el contenido sexual con menores, el terrorismo, el odio, el acoso y la difamación, el engaño en elecciones o en salud pública, el uso ilícito de datos personales, las armas y el uso militar. A quien se dé acceso hay que obligarlo a condiciones al menos igual de protectoras.",
	},
	Yue2NonCommercial: {
		Summary: "Solo no comercial, con atribución: puedes usar las canciones para ti y compartirlas, pero no venderlas ni usarlas en un negocio. Los autores de YuE2 dan a los creadores individuales un permiso aparte para vender sus propias canciones; pídeselo a ellos, Veritmo no lo concede.",
	},
}
