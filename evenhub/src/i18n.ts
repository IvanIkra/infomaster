// The plugin speaks the language of the phone: Russian, else English (the server's strings follow the app's language).
export type Lang = 'ru' | 'en'

export function pickLang(languages: readonly string[] | undefined): Lang {
  const first = (languages ?? [])[0] ?? ''
  return first.toLowerCase().startsWith('ru') ? 'ru' : 'en'
}

const ru = {
  title: 'Сроки',
  loading: 'Загружаю сроки…',
  noDeadlines: 'Сроков нет',
  needKey: 'Нужен ключ.\nОткройте плагин infomaster на телефоне и введите его.',
  badKey: 'Сервер не принял ключ.\nПроверьте его на странице плагина в телефоне.',
  offline: 'Нет связи с сервером.\nЖест контекстного меню — «Обновить».',
  refresh: 'Обновить',
  due: 'Срок',
  overdue: 'просрочено',
  source: 'Источник',
  more: 'ещё',
  sources: { hseapp: 'HSE App X', tg: 'Telegram', mail: 'почта' } as Record<string, string>,
  phone: {
    heading: 'infomaster',
    lead: 'Сроки и дедлайны на очках. Ключ — тот же, что в EVENHUB_KEY на сервере.',
    keyLabel: 'Ключ доступа',
    keyHint: '16 и более символов: латиница, цифры, «-» и «_».',
    save: 'Сохранить ключ',
    check: 'Проверить связь',
    saved: 'Ключ сохранён.',
    savedAlready: 'Ключ уже сохранён. Новый заменит его.',
    badFormat: 'Ключ не такой, как ждёт сервер (16 и более символов A–Z, a–z, 0–9, «-», «_»).',
    saveFailed: 'Приложение Even не сохранило ключ. Попробуйте ещё раз.',
    readBackFailed: 'Ключ записан, но прочитать его обратно не удалось.',
    checking: 'Проверяю…',
    checkOk: (n: number) => `Связь есть, сроков: ${n}.`,
    checkBadKey: 'Сервер не принял ключ.',
    checkOffline: 'Сервер не отвечает или не разрешён плагину.',
    noKey: 'Сначала сохраните ключ.',
    noBridge: 'Страница открыта вне приложения Even: сохранить ключ и показать сроки на очках нельзя.',
    stepsHeading: 'Порядок настройки',
    steps: [
      'Сохраните ключ здесь.',
      'Добавьте виджет infomaster на дашборд очков. Его первый запрос запоминает ваши очки на сервере.',
      'Только после этого включите оповещения: Настройки → Общие → Уведомления → Очки → Источники → Плагины → infomaster.',
    ],
  },
}

const en: typeof ru = {
  title: 'Deadlines',
  loading: 'Loading deadlines…',
  noDeadlines: 'No deadlines',
  needKey: 'A key is needed.\nOpen the infomaster plugin on the phone and enter it.',
  badKey: 'The server refused the key.\nCheck it on the plugin page in the phone.',
  offline: 'The server is out of reach.\nUse the context menu: «Refresh».',
  refresh: 'Refresh',
  due: 'Due',
  overdue: 'overdue',
  source: 'Source',
  more: 'more',
  sources: { hseapp: 'HSE App X', tg: 'Telegram', mail: 'mail' },
  phone: {
    heading: 'infomaster',
    lead: 'Deadlines on the glasses. The key is the server\'s EVENHUB_KEY.',
    keyLabel: 'Access key',
    keyHint: '16 or more characters: Latin letters, digits, "-" and "_".',
    save: 'Save the key',
    check: 'Check the connection',
    saved: 'The key is saved.',
    savedAlready: 'A key is already saved. A new one replaces it.',
    badFormat: 'Not the shape the server wants (16 or more of A–Z, a–z, 0–9, "-", "_").',
    saveFailed: 'The Even app did not save the key. Try again.',
    readBackFailed: 'The key was written, but could not be read back.',
    checking: 'Checking…',
    checkOk: (n: number) => `Connected, deadlines: ${n}.`,
    checkBadKey: 'The server refused the key.',
    checkOffline: 'The server does not answer, or the plugin is not allowed to reach it.',
    noKey: 'Save the key first.',
    noBridge: 'The page is open outside the Even app: the key cannot be saved nor the deadlines shown on the glasses.',
    stepsHeading: 'Setting up, in this order',
    steps: [
      'Save the key here.',
      'Add the infomaster widget to the glasses dashboard. Its first request teaches the server which glasses are yours.',
      'Only then turn on notifications: Settings → General → Notifications → Glasses → Sources → Plugins → infomaster.',
    ],
  },
}

export type Strings = typeof ru
export const strings = (lang: Lang): Strings => (lang === 'ru' ? ru : en)
