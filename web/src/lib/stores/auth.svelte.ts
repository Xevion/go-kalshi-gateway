import { getApiKey, setApiKey as saveApiKey, clearApiKey as removeApiKey } from '$lib/api';

class AuthState {
	key = $state<string | null>(null);

	get isAuthenticated(): boolean {
		return this.key !== null && this.key.length > 0;
	}

	init(): void {
		this.key = getApiKey();
	}

	setKey(key: string): void {
		this.key = key;
		saveApiKey(key);
	}

	clearKey(): void {
		this.key = null;
		removeApiKey();
	}
}

export const auth = new AuthState();
