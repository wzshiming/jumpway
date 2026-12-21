import { expect, test } from 'vitest';
import { commandDraft, commandErrors, pacValid, readCommands } from './systemProxySettings';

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

test('readCommands leaves out wholly empty items, trims names and keeps commands as typed', () => {
	const drafts = [
		commandDraft({ name: ' a ', command: 'x=1 ' }),
		commandDraft(),
		commandDraft({ name: 'b', command: 'y' })
	];
	expect(readCommands(drafts)).toEqual([
		{ name: 'a', command: 'x=1 ' },
		{ name: 'b', command: 'y' }
	]);
});

test('commandErrors marks a missing name or command and a name used before, by item', () => {
	const [noName, noCommand, first, again, empty] = [
		commandDraft({ name: ' ', command: 'x' }),
		commandDraft({ name: 'n', command: '  ' }),
		commandDraft({ name: 'a', command: 'x' }),
		commandDraft({ name: ' a', command: 'y' }),
		commandDraft()
	];
	expect(commandErrors([noName, noCommand, first, again, empty])).toEqual({
		[noName.id]: { name: 'systemProxy.commandNameEmpty' },
		[noCommand.id]: { command: 'systemProxy.commandEmpty' },
		[again.id]: { name: 'systemProxy.commandsDuplicate' }
	});
});
