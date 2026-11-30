import {createRequire} from 'node:module';
import {mkdirSync, readFileSync} from 'node:fs';
const require = createRequire(import.meta.url);
const {chromium} = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const origin = process.env.RF_UI_ORIGIN || 'http://127.0.0.1:8080';
const shots = '/tmp/rf-ui';
mkdirSync(shots, {recursive: true});
const browser = await chromium.launch({headless: true, executablePath: process.env.RF_CHROME_PATH || undefined, args: ['--no-sandbox']});
const page = await browser.newPage({viewport: {width: 1440, height: 1000}});
const errors = [];
page.on('pageerror', (e) => errors.push(e.message));
const code = readFileSync(process.env.RF_TEST_CODE_FILE || '/tmp/runner-fleet-ui-code', 'utf8').trim();
await page.goto(origin);
await page.screenshot({path: shots + '/gate-desktop.png', fullPage: true});
await page.setViewportSize({width: 390, height: 844});
await page.screenshot({path: shots + '/gate-390.png', fullPage: true});
const gateOverflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 2);
if (gateOverflow) {
  throw Error('gate horizontal overflow');
}
await page.setViewportSize({width: 320, height: 720});
await page.screenshot({path: shots + '/gate-320.png', fullPage: true});
await page.setViewportSize({width: 1440, height: 1000});
await page.getByLabel('Código de uso único').fill(code);
await page.getByLabel('E-mail', {exact: true}).fill('admin@fleet.test');
await page.getByLabel('Senha', {exact: true}).fill('test secure password');
await page.getByRole('button', {name: 'Criar administrador'}).click();
await page.getByRole('button', {name: 'Entrar', exact: true}).click();
await page.getByRole('heading', {name: 'Visão geral', exact: true}).waitFor();
await page.screenshot({path: shots + '/overview.png', fullPage: true});
await page.getByRole('button', {name: 'Instalar runner'}).first().click();
await page.getByRole('heading', {name: 'Confirme a senha'}).waitFor();
await page.getByLabel('Senha', {exact: true}).fill('test secure password');
await page.getByRole('button', {name: 'Continuar', exact: true}).click();
await page.getByRole('heading', {name: 'Cadastrar máquina'}).waitFor();
await page.getByLabel('Código, uma vez, 15 minutos').waitFor();
const enrollmentCode = await page.getByLabel('Código, uma vez, 15 minutos').inputValue();
const command = await page.locator('.modal pre').innerText();
if (!command.includes('mktemp /tmp/runner-fleet-install.') || !command.includes('RF_SERVER=') || command.includes('/root/') || command.includes('RF_CODE_FILE') || command.includes('umask') || command.includes('cat')) {
  throw Error('enrollment command drifted');
}
if (command.includes(enrollmentCode)) {
  throw Error('enrollment code leaked into the command');
}
await page.getByText('Não coloque o código no comando.', {exact: false}).waitFor();
await page.screenshot({path: shots + '/enrollment.png', fullPage: true});
await page.getByRole('dialog').getByRole('button', {name: 'Fechar', exact: true}).click();
const pages = {
  'Repositórios': '/repositorios',
  'Migração': '/migracao',
  'Máquinas': '/maquinas',
  'Conjuntos': '/conjuntos',
  'Execuções': '/execucoes',
  'Alertas': '/alertas',
  'Auditoria': '/auditoria',
  'Configurações': '/configuracoes',
};
for (const [tab, path] of Object.entries(pages)) {
  await page.locator('nav').getByRole('link', {name: tab, exact: true}).click();
  await page.locator('header h1').filter({hasText: tab}).waitFor();
  if (new URL(page.url()).pathname !== path) {
    throw Error('page url drifted: ' + tab);
  }
  await page.screenshot({path: shots + '/' + tab + '.png', fullPage: true});
}
await page.getByText('Leitura: Metadata, Contents e Actions.', {exact: false}).waitFor();
await page.getByText('Retenção, preço e alertas', {exact: false}).click();
await page.getByLabel('Registros (dias)').fill('15');
await page.getByRole('button', {name: 'Salvar preferências'}).click();
await page.getByText('Preferências salvas.', {exact: false}).waitFor();
await page.locator('nav').getByRole('link', {name: 'Conjuntos', exact: true}).click();
await page.getByRole('button', {name: 'Criar conjunto'}).click();
await page.getByText('Conjunto de organização exige grupo de runners restrito.', {exact: false}).waitFor();
await page.getByRole('checkbox', {name: 'Este conjunto só executa código que eu confio.'}).waitFor();
await page.getByLabel('Nome', {exact: true}).fill('UI pool');
await page.getByText('Limites, peso e capacidade extra', {exact: false}).click();
await page.getByRole('button', {name: 'Usar EC2 Spot'}).click();
await page.getByLabel('Região AWS').waitFor();
await page.getByLabel('Tipos sob demanda, se o Spot faltar').waitFor();
await page.screenshot({path: shots + '/pool-spot.png', fullPage: true});
await page.getByRole('dialog').getByRole('button', {name: 'Fechar', exact: true}).click();
await page.setViewportSize({width: 390, height: 844});
await page.locator('nav').getByRole('link', {name: 'Visão geral', exact: true}).click();
await page.screenshot({path: shots + '/overview-390.png', fullPage: true});
const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 2);
if (overflow) {
  throw Error('mobile horizontal overflow');
}
await page.setViewportSize({width: 320, height: 720});
await page.screenshot({path: shots + '/overview-320.png', fullPage: true});
const narrow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 2);
if (narrow) {
  throw Error('320 horizontal overflow');
}
if (errors.length) {
  throw Error(errors.join('\n'));
}
await browser.close();
console.log('UI E2E passed: setup, login, elevation, enrollment, navigation, preferences, Spot pool form, 390 and 320.');
