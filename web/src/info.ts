function renderAbout(root: HTMLElement): void {
  root.innerHTML = pageLead('关于这个网站', '', 'about') +
    '<div class="wrap info-layout"><div><section>' + sectionHead('这是什么') +
    '<p>这里用虚构车辆展示行程、充电和电池记录。路线与地点都绘在本站的示意地图上。</p></section><section>' +
    sectionHead('隐私') + '<p>页面使用同一份手工编写的示例明细。浏览时不会连接车辆、地图服务或邮箱。</p></section><section>' +
    sectionHead('项目归属') + '<p>这是个人独立项目，与特斯拉公司无隶属关系。</p></section>' +
    (Object.keys(CAR_MODELS).length ? '<section>' + sectionHead('3D 车模') + '<p>已减面并调整材质。</p>' + Object.values(CAR_MODELS).map(car =>
      '<p><a href="' + esc(car.source) + '" target="_blank" rel="noopener noreferrer">' + esc(car.title) + ' ↗</a>，作者 ' + esc(car.author) + '，' + esc(car.license) + '</p>').join('') + '</section>' : '') + '</div>' +
    '<section>' + sectionHead('自己运行演示站') + '<ol class="howto"><li><b>取得项目</b>' +
    '<p>复制项目至本机。</p></li>' +
    '<li><b>构建静态页面</b><p>安装 Go 和 Node.js，在项目根目录运行以下命令。</p>' +
    '<pre>npm ci --prefix web\nnpm run build --prefix web</pre></li><li><b>打开概览</b><p>在浏览器中打开 <code>dist/demo/index.html</code>。构建完成后，十个页面均可离线浏览。</p></li></ol>' +
    '<details><summary>关于真实车辆接入</summary><ol><li>申请自己的国区开发者应用，使用只读车辆和位置权限。</li>' +
    '<li>准备域名和 HTTPS，托管公钥并完成应用注册。</li><li>在自己的服务器配置身份绑定、密钥和账单上限。</li>' +
    '<li>车主授权并配对虚拟钥匙，验证车辆和接收端支持遥测后下发采集配置。</li></ol>' +
    '<p>这份演示可在本机离线浏览。车主入口由运行本站的 Go 服务提供。</p></details></section></div>';
}

function renderLogin(root: HTMLElement): void {
  const states = [
    ['正常登录', '车主可以从启用登录的站点发起授权。'],
    ['账号不匹配', '本站只认预设的车主账号。其他账号没有私有数据访问权限。'],
    ['采集授权失效', '采集需要车主重新授权。历史记录仍受网站会话保护。'],
    ['开发者应用未启用', '站点仅开放示例数据。'],
    ['取消授权', '授权流程已取消，可以返回示例概览。'],
    ['网站会话过期', '查看私有历史需要重新登录。']
  ];
  root.innerHTML = pageLead('车主登录', '', 'login') +
    '<div class="wrap login-body"><section class="panel signin"><h2>用特斯拉账号登录</h2><p>开发者应用尚未启用。当前只能浏览虚构车辆记录。</p>' +
    '<div class="toolbar"><button type="button" disabled>用特斯拉账号登录</button><a class="button" href="index.html">浏览示例</a></div></section>' +
    '<details class="login-states"><summary>登录状态示例</summary>' + states.map(([title, text]) =>
      '<div><h3>' + title + '</h3><p>' + text + '</p></div>').join('') + '</details></div>';
}
