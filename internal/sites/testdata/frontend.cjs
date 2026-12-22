const assert = require('node:assert/strict')
const fs = require('node:fs')
const { chromium } = require('playwright')
const [open, closed, width, dir] = process.argv.slice(2)

async function run(browser) {
  for (const origin of [open, closed]) assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
  const context = await browser.newContext({
    serviceWorkers: 'block',
    viewport: { width: Number(width), height: 844 },
    isMobile: width === '390',
    hasTouch: width === '390',
    permissions: ['local-network-access', 'clipboard-read', 'clipboard-write'],
  })
  const page = await context.newPage()
  page.setDefaultTimeout(5000)
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  let snippet
  await context.route('**/*', (route) => {
    const url = new URL(route.request().url())
    if (![open, closed].includes(url.origin)) {
      errors.push(url.origin)
      return route.abort()
    }
    if (url.pathname === '/article')
      return route.fulfill({ contentType: 'text/html;charset=utf-8', body: snippet })
    return route.continue()
  })
  async function layout(name) {
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, name)
  }
  async function copy(label) {
    const button = page.getByRole('button', { name: label })
    await button.click()
    await button.waitFor({ state: 'hidden' })
    return page.evaluate(() => navigator.clipboard.readText())
  }
  await Promise.all([page.waitForResponse(open + '/qiezi/api/config'), page.goto(open)])
  await page.locator('.editor').waitFor()
  assert.equal(await page.locator('.stats').count(), 0)
  assert.ok((await copy('复制代码')).includes(open + '/qiezijs/'))
  await page.getByText('核心特性', { exact: true }).first().click()
  assert.equal(page.url(), open + '/#features')
  await page.getByText('立即接入').click()
  const image = page.locator('.challenge img')
  const first = await image.getAttribute('src')
  await page.getByText('换一张').click()
  assert.notEqual(await image.getAttribute('src'), first)
  assert.equal(page.url(), open + '/manage/#/application/sign')
  await layout('register')
  await page.getByLabel('网站名').fill('测试站点')
  await page.getByLabel('域名').fill('example.org')
  const code = page.getByLabel('图形验证码')
  await code.fill('00000')
  await page.locator('form button.primary').click()
  await page.getByText('验证码错误').waitFor()
  await code.fill(fs.readFileSync(dir + '/answer', 'utf8'))
  await page.locator('form button.primary').click()
  await page.getByText('注册成功').waitFor()
  await layout('success')
  const [key, secret] = await page.locator('.credential code').allTextContents()
  assert.equal(await copy('复制 Key'), key)
  assert.equal(await copy('复制 Secret'), secret)
  snippet = await copy('复制代码')
  assert.ok(snippet.includes(key) && !snippet.includes(secret))
  assert.equal(snippet, (await page.locator('.src code').allTextContents()).join('\n'))
  await page.goto(closed + '/article?x=1#read')
  await page.locator('#qieziStatisticHtmlPostPv', { hasText: '1' }).waitFor()
  await page.goto(closed)
  await page.locator('.stats').waitFor()
  assert.deepEqual(await page.locator('.metric b').allTextContents(), ['2', '1', '1'])
  await layout('home')
  assert.ok((await copy('复制代码')).includes(closed + '/qiezijs/'))
  await page.locator('footer a').click()
  await page.locator('.stats').waitFor()
  assert.deepEqual(await page.locator('.metric b').allTextContents(), ['3', '1', '1'])
  await layout('manage')
  await page.locator('.options a').first().click()
  await page.getByText('注册已关闭', { exact: true }).waitFor()
  await page.locator('.panel a').click()
  assert.equal(page.url(), closed + '/manage/#/download')
  await layout('download')
  await page.getByLabel('站点 Key').fill(key)
  await page.getByLabel('站点 Secret').fill('wrong')
  await page.getByText('下载 Excel').click()
  await page
    .getByRole('alert')
    .filter({ hasText: /不正确/ })
    .waitFor()
  await page.getByLabel('站点 Secret').fill(secret)
  const download = page.waitForEvent('download')
  await page.getByText('下载 Excel').click()
  await (await download).saveAs(dir + '/report.xlsx')
  assert.deepEqual(errors, [])
}
chromium.launch().then(async (browser) => {
  try {
    await run(browser)
  } finally {
    await browser.close()
  }
})
