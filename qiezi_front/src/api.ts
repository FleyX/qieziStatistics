export interface Config {
  registrationEnabled: boolean
  publicUrl: string
  siteKey: string
}

export interface Credentials {
  key: string
  secret: string
}

const api = '/qiezi/api/'

export async function getConfig(): Promise<Config> {
  const response = await fetch(api + 'config')
  if (!response.ok) throw new Error()
  return response.json()
}

export async function request<T>(path: string, body?: object): Promise<T> {
  const response = await fetch(
    api + path,
    body && {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    },
  )
  if (!response.ok) throw new Error('服务暂不可用，请稍后重试。')
  const result = await response.json()
  if (result.code !== 1) throw new Error(result.message || '请求失败，请重试。')
  return result.data
}

export async function download(credentials: Credentials) {
  if (!(await request<boolean>('application/check', credentials))) {
    throw new Error('站点 Key 或站点 Secret 不正确，请检查后重试。')
  }
  const query = new URLSearchParams({ ...credentials })
  const response = await fetch(api + 'application/download?' + query, { cache: 'no-store' })
  if (!response.ok || !response.headers.get('content-type')?.includes('spreadsheetml.sheet')) {
    throw new Error('导出失败，请检查凭证或稍后重试。')
  }
  const url = URL.createObjectURL(await response.blob())
  const link = document.createElement('a')
  link.href = url
  const filename = response.headers.get('content-disposition')?.split("utf-8''")[1]
  link.download = filename ? decodeURIComponent(filename) : '站点导出数据.xlsx'
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 60000)
}

export function feedback(error: unknown) {
  return error instanceof Error && error.name === 'Error' ? error.message : '网络异常，请稍后重试。'
}
