import { changedFields, type Changed } from './changedFields';
import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import type { CopyCommand, SystemProxy } from './types';

// The system proxy settings as the Settings page edits them: the proxies of the system it sets,
// whether no_proxy bypasses them, the PAC, the automatic detection, whether it turns off the rest,
// and the commands of Copy Proxy Command, one per line as name = command. Fields left at their
// defaults are not saved.

// The proxies of the system an absent protocols sets, as config.DefaultSystemProxyProtocols.
export const DEFAULT_SYSTEM_PROXY_PROTOCOLS = ['http', 'https'] as const;
export const SYSTEM_PROXY_PROTOCOLS = ['http', 'https', 'socks', 'ftp'] as const;
export type SystemProxyProtocol = (typeof SYSTEM_PROXY_PROTOCOLS)[number];

// What Copy Proxy Command offers when copy_commands is absent, as config.DefaultCopyCommands.
export const DEFAULT_COPY_COMMANDS: CopyCommand[] = [
	{ name: 'Shell', command: 'export http_proxy=http://{address} https_proxy=http://{address}; ' },
	{
		name: 'Shell git',
		command: `export GIT_SSH_COMMAND='ssh -o ProxyCommand="nc -x {address} %h %p"' http_proxy=http://{address} https_proxy=http://{address}; `
	},
	{
		name: 'Cmd',
		command: `set "http_proxy=http://{address}" && set "https_proxy=http://{address}"`
	},
	{
		name: 'Cmd git',
		command: `set "GIT_SSH_COMMAND=ssh -o ProxyCommand='connect -S {address} %h %p'" && set "http_proxy=http://{address}" && set "https_proxy=http://{address}"`
	},
	{
		name: 'PowerShell',
		command: "$env:http_proxy='http://{address}'; $env:https_proxy='http://{address}'; "
	},
	{
		name: 'PowerShell git',
		command: `$env:GIT_SSH_COMMAND='ssh -o ProxyCommand="connect -S {address} %h %p"'; $env:http_proxy='http://{address}'; $env:https_proxy='http://{address}'; `
	}
];

export interface SystemProxyDraft {
	protocols: Record<SystemProxyProtocol, boolean>;
	bypass: boolean;
	pac: string;
	autoDetect: boolean;
	exclusive: boolean;
	commands: string;
}

export interface SystemProxyErrors {
	protocols?: MessageKey;
	pac?: MessageKey;
	commands?: MessageKey;
}

type SystemProxyReadResult =
	{ ok: true; systemProxy: SystemProxy } | { ok: false; errors: SystemProxyErrors };

// The commands one per line, as name = command; the command keeps its spaces but those after the =.
export const commandsText = (commands: CopyCommand[]): string =>
	commands.map((command) => `${command.name} = ${command.command}`).join('\n');

export function systemProxyDraftFrom(stored: SystemProxy | null | undefined): SystemProxyDraft {
	const protocols = list(stored?.protocols);
	const chosen: readonly string[] = protocols.length ? protocols : DEFAULT_SYSTEM_PROXY_PROTOCOLS;
	const commands = list(stored?.copy_commands);
	return {
		protocols: {
			http: chosen.includes('http'),
			https: chosen.includes('https'),
			socks: chosen.includes('socks'),
			ftp: chosen.includes('ftp')
		},
		bypass: stored?.bypass ?? false,
		pac: stored?.pac ?? '',
		autoDetect: stored?.auto_detect ?? false,
		exclusive: stored?.exclusive ?? false,
		commands: commandsText(commands.length ? commands : DEFAULT_COPY_COMMANDS)
	};
}

const chosenProtocols = (draft: SystemProxyDraft): SystemProxyProtocol[] =>
	SYSTEM_PROXY_PROTOCOLS.filter((protocol) => draft.protocols[protocol]);

// The commands of the lines that are not blank, or null for a line without a name and a command.
export function readCommands(text: string): CopyCommand[] | null {
	const commands: CopyCommand[] = [];
	for (const line of text.split('\n')) {
		if (!line.trim()) continue;
		const at = line.indexOf('=');
		const name = at < 0 ? '' : line.slice(0, at).trim();
		const command = at < 0 ? '' : line.slice(at + 1).replace(/^\s+/, '');
		if (!name || !command.trim()) return null;
		commands.push({ name, command });
	}
	return commands;
}

const normal = (draft: SystemProxyDraft) => ({
	protocols: chosenProtocols(draft),
	bypass: draft.bypass,
	pac: draft.pac.trim(),
	autoDetect: draft.autoDetect,
	exclusive: draft.exclusive,
	commands: readCommands(draft.commands) ?? draft.commands.trim()
});

export const systemProxyChanged = (draft: SystemProxyDraft): Changed<SystemProxyDraft> =>
	changedFields<SystemProxyDraft>(normal(draft), normal(systemProxyDraftFrom(null)));

export function readSystemProxy(draft: SystemProxyDraft): SystemProxyReadResult {
	const errors: SystemProxyErrors = {};
	const protocols = chosenProtocols(draft);
	if (!protocols.length) errors.protocols = 'systemProxy.protocolsEmpty';
	const pac = draft.pac.trim();
	if (pac && !pacValid(pac)) errors.pac = 'systemProxy.pacInvalid';
	const commands = readCommands(draft.commands);
	if (commands === null) errors.commands = 'systemProxy.commandsInvalid';
	else if (new Set(commands.map((command) => command.name)).size !== commands.length)
		errors.commands = 'systemProxy.commandsDuplicate';
	if (errors.protocols || errors.pac || errors.commands || commands === null)
		return { ok: false, errors };
	const changed = systemProxyChanged(draft);
	const systemProxy: SystemProxy = {};
	if (changed.protocols) systemProxy.protocols = protocols;
	if (draft.bypass) systemProxy.bypass = true;
	if (pac) systemProxy.pac = pac;
	if (draft.autoDetect) systemProxy.auto_detect = true;
	if (draft.exclusive) systemProxy.exclusive = true;
	// No command at all stands for the defaults too.
	if (changed.commands && commands.length) systemProxy.copy_commands = commands;
	return { ok: true, systemProxy };
}

// Whether pac, its placeholders filled in, is an absolute URL a system can fetch, as the server checks it.
export function pacValid(pac: string): boolean {
	const filled = pac
		.replaceAll('{address}', '127.0.0.1:1')
		.replaceAll('{host}', '127.0.0.1')
		.replaceAll('{port}', '1');
	const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(filled);
	if (!scheme) return false;
	return !/^https?$/i.test(scheme[1]) || /^https?:\/\/[^/?#]/i.test(filled);
}

export const systemProxySnapshot = (draft: SystemProxyDraft): string =>
	JSON.stringify(normal(draft));
