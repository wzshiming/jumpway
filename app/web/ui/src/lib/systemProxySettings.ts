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

// The statements of the default commands that set the proxy variables, one variable each, as
// config.DefaultCopyCommands.
const SHELL_PROXY = [
	'export http_proxy=http://{address}',
	'export https_proxy=http://{address}',
	"export no_proxy='{no_proxy}'",
	'export HTTP_PROXY=http://{address}',
	'export HTTPS_PROXY=http://{address}',
	"export NO_PROXY='{no_proxy}'"
];
const CMD_PROXY = [
	'set "http_proxy=http://{address}"',
	'set "https_proxy=http://{address}"',
	'set "no_proxy={no_proxy}"'
];
const POWERSHELL_PROXY = [
	"$env:http_proxy='http://{address}'",
	"$env:https_proxy='http://{address}'",
	"$env:no_proxy='{no_proxy}'"
];
// A command of the statements, a line each, as sh, cmd and PowerShell all run them pasted.
const statements = (...lines: string[]) => lines.join('\n');

// What Copy Proxy Command offers when copy_commands is absent, as config.DefaultCopyCommands.
export const DEFAULT_COPY_COMMANDS: CopyCommand[] = [
	{ name: 'Shell', command: statements(...SHELL_PROXY) },
	{
		name: 'Shell git',
		command: statements(
			`export GIT_SSH_COMMAND='ssh -o ProxyCommand="nc -x {address} %h %p"'`,
			...SHELL_PROXY
		)
	},
	{ name: 'Cmd', command: statements(...CMD_PROXY) },
	{
		name: 'Cmd git',
		command: statements(
			`set "GIT_SSH_COMMAND=ssh -o ProxyCommand='connect -S {address} %h %p'"`,
			...CMD_PROXY
		)
	},
	{ name: 'PowerShell', command: statements(...POWERSHELL_PROXY) },
	{
		name: 'PowerShell git',
		command: statements(
			`$env:GIT_SSH_COMMAND='ssh -o ProxyCommand="connect -S {address} %h %p"'`,
			...POWERSHELL_PROXY
		)
	}
];

export interface SystemProxyDraft {
	protocols: Record<SystemProxyProtocol, boolean>;
	bypass: boolean;
	pac: string;
	autoDetect: boolean;
	exclusive: boolean;
	commands: CommandDraft[];
}

// An item of Copy Proxy Command as the form edits it; id tells the items apart while they are
// added, removed and edited.
export interface CommandDraft {
	id: number;
	name: string;
	command: string;
}

// What is wrong with the name and the command of an item, by its id.
export interface CommandErrors {
	name?: MessageKey;
	command?: MessageKey;
}

export interface SystemProxyErrors {
	protocols?: MessageKey;
	pac?: MessageKey;
	commands?: Record<number, CommandErrors>;
}

type SystemProxyReadResult =
	{ ok: true; systemProxy: SystemProxy } | { ok: false; errors: SystemProxyErrors };

let nextCommandId = 0;

// A new item of Copy Proxy Command, empty unless command says otherwise.
export const commandDraft = (command: CopyCommand = { name: '', command: '' }): CommandDraft => ({
	id: nextCommandId++,
	name: command.name,
	command: command.command
});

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
		commands: (commands.length ? commands : DEFAULT_COPY_COMMANDS).map((command) =>
			commandDraft(command)
		)
	};
}

const chosenProtocols = (draft: SystemProxyDraft): SystemProxyProtocol[] =>
	SYSTEM_PROXY_PROTOCOLS.filter((protocol) => draft.protocols[protocol]);

// The commands of the items, their names trimmed; an item left wholly empty is left out. The
// command is kept as typed: a trailing space may be meant to separate it from what follows.
export const readCommands = (drafts: CommandDraft[]): CopyCommand[] =>
	drafts
		.filter((draft) => draft.name.trim() || draft.command.trim())
		.map((draft) => ({ name: draft.name.trim(), command: draft.command }));

// What is wrong with each item, by its id: a name or a command missing, or a name used before.
export function commandErrors(drafts: CommandDraft[]): Record<number, CommandErrors> {
	const errors: Record<number, CommandErrors> = {};
	const seen = new Set<string>();
	for (const draft of drafts) {
		const name = draft.name.trim();
		if (!name && !draft.command.trim()) continue;
		const error: CommandErrors = {};
		if (!name) error.name = 'systemProxy.commandNameEmpty';
		else if (seen.has(name)) error.name = 'systemProxy.commandsDuplicate';
		if (!draft.command.trim()) error.command = 'systemProxy.commandEmpty';
		seen.add(name);
		if (error.name || error.command) errors[draft.id] = error;
	}
	return errors;
}

const normal = (draft: SystemProxyDraft) => ({
	protocols: chosenProtocols(draft),
	bypass: draft.bypass,
	pac: draft.pac.trim(),
	autoDetect: draft.autoDetect,
	exclusive: draft.exclusive,
	commands: readCommands(draft.commands)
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
	const wrong = commandErrors(draft.commands);
	if (Object.keys(wrong).length) errors.commands = wrong;
	if (errors.protocols || errors.pac || errors.commands) return { ok: false, errors };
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

// The placeholders of the commands, as config.CopyCommand.Expand fills them in.
export const COPY_PLACEHOLDERS = ['address', 'host', 'port', 'no_proxy', 'pac'] as const;

// The placeholders of command the commands do not know, each once, written with their braces: a
// lowercase name in braces, unless a $ comes first, which shells and PowerShell read as their own.
export function unknownPlaceholders(command: string): string[] {
	const known: readonly string[] = COPY_PLACEHOLDERS;
	const unknown = new Set<string>();
	for (const match of command.matchAll(/(?<!\$)\{([a-z_]+)\}/g))
		if (!known.includes(match[1])) unknown.add(match[0]);
	return [...unknown];
}

// text with insertion in place of what start to end selects, and where the caret goes after it.
export function insertText(
	text: string,
	start: number,
	end: number,
	insertion: string
): { text: string; caret: number } {
	return {
		text: text.slice(0, start) + insertion + text.slice(end),
		caret: start + insertion.length
	};
}
