// Fold makes text comparable the way the server's search does: lower
// case, without accents, ß as ss.
export function Fold(s: string): string {
	return s
		.toLowerCase()
		.replace(/ä/g, 'a')
		.replace(/ö/g, 'o')
		.replace(/ü/g, 'u')
		.replace(/ß/g, 'ss')
		.normalize('NFD')
		.replace(/\p{Mn}/gu, '');
}
