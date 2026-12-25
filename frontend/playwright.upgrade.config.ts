import { defineConfig, devices } from '@playwright/test';

const baseURL = process.env.CONTRACT_BASE_URL;
if (!baseURL) throw new Error('Run bash scripts/verify-upgrade.sh to start the upgrade test application.');

export default defineConfig({
	testDir: './upgrade',
	timeout: 90_000,
	use: { baseURL, locale: 'en-US', timezoneId: 'UTC', actionTimeout: 8_000, trace: 'retain-on-failure' },
	projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }]
});
