/**
 * 托盘菜单构建（主进程使用）
 */
function buildTrayMenu(handlers) {
  const { Menu } = require('electron')
  const template = [
    {
      label: '打开AI工作台',
      click: () => handlers.showWindow(),
    },
    {
      label: '新建对话',
      click: () => handlers.navigate('/workspace?new=1'),
    },
    { type: 'separator' },
    {
      label: handlers.notificationsEnabled ? '暂停通知' : '启用通知',
      click: () => handlers.toggleNotifications(),
    },
    {
      label: '清除登录状态',
      click: () => handlers.clearLoginState(),
    },
    { type: 'separator' },
    {
      label: `关于 AI助手 客户端 v${handlers.version}`,
      click: () => handlers.about(),
    },
    {
      label: '退出',
      click: () => handlers.quit(),
    },
  ]
  return Menu.buildFromTemplate(template)
}

module.exports = { buildTrayMenu }
