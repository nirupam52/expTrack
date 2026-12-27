import { defineConfig, devices } from '@playwright/test';

const baseURL = process.env.CONTRACT_BASE_URL;
if (!baseURL) throw new Error('Set CONTRACT_BASE_URL to a running ExpTrack instance.');

export default defineConfig({
	testDir: './contract',
	timeout: 45_000,
	use: { baseURL, locale: 'en-US', actionTimeout: 8_000, trace: 'retain-on-failure' },
	projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }]
});
