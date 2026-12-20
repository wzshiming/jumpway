import { expect, test } from 'vitest';
import { pacValid, readCommands } from './systemProxySettings';

test('pacValid takes absolute URLs as the server does, after filling in the placeholders', () => {
	for (const pac of [
		'http://{address}/proxy.pac',
		'https://wpad.lan/p.pac',
		'file:///etc/proxy.pac'
	])
		expect(pacValid(pac), pac).toBe(true);
	for (const pac of ['proxy.pac', 'http:///proxy.pac', 'https://', '/etc/proxy.pac'])
		expect(pacValid(pac), pac).toBe(false);
});

test('readCommands splits each line at its first =, keeping the spaces of the command but those after the =', () => {
	expect(readCommands('a = x=1 \n\n b=  y ')).toEqual([
		{ name: 'a', command: 'x=1 ' },
		{ name: 'b', command: 'y ' }
	]);
	expect(readCommands('no name')).toBeNull();
	expect(readCommands('= x')).toBeNull();
	expect(readCommands('a =  ')).toBeNull();
});
