// A JSON array the server may send as null or leave out, read as an array either way.
export const list = <T>(value: T[] | null | undefined): T[] => (Array.isArray(value) ? value : []);
