import type { CopyCommands, SystemProxy } from '../../src/lib/types.ts';

// What POST /apis/configs/system-proxy/copy-commands answers: the commands expanded as the tray
// would copy them for office, a local HTTP proxy rule, with a fixed no_proxy list; the server
// expands config.DefaultCopyCommands for no command, which the form never asks for.
export const COPY_RULE = 'office';
export const COPY_ADDRESS = '127.0.0.1:18097';
export const COPY_NO_PROXY = 'localhost,127.0.0.0/8';

export function copyCommandsFixture(request: {
	rule?: string;
	system_proxy: SystemProxy;
}): CopyCommands {
	const [host, port] = [COPY_ADDRESS.split(':')[0], COPY_ADDRESS.split(':')[1]];
	const pac = (request.system_proxy.pac ?? '')
		.replaceAll('{address}', COPY_ADDRESS)
		.replaceAll('{host}', host)
		.replaceAll('{port}', port);
	const expand = (command: string) =>
		command
			.replaceAll('{address}', COPY_ADDRESS)
			.replaceAll('{host}', host)
			.replaceAll('{port}', port)
			.replaceAll('{no_proxy}', COPY_NO_PROXY)
			.replaceAll('{pac}', pac);
	return {
		rule: request.rule || COPY_RULE,
		address: COPY_ADDRESS,
		commands: (request.system_proxy.copy_commands ?? []).map((command) => ({
			name: command.name,
			command: expand(command.command)
		}))
	};
}
