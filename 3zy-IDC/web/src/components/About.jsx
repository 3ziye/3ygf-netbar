export default function About({ version, onClose }) {
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-card about-card" role="dialog" aria-modal="true" aria-label="关于" onClick={(e) => e.stopPropagation()}>
        <button className="about-close" onClick={onClose} aria-label="关闭">&times;</button>
        <div className="about-head">
          <img className="about-logo" src="/icons/favicon-128x128.png" alt="三叶芽" />
          <div>
            <h2 className="about-title">三叶芽</h2>
            <div className="about-subtitle">三叶工坊软件套件 · IDC Console</div>
            <div className="about-version">版本 {version || '-'}</div>
          </div>
        </div>
        <div className="about-body">
          <p className="about-desc">
            三叶芽（三叶工坊软件套件）是面向网咖、网吧与电竞场馆的一体化软件套件，采用三层更新架构，覆盖 IDC 中心机房、门店服务端、游戏软件同步、无盘服务、顾客机与收银台全链路。IDC Console 负责上游资源与运营管理。
          </p>
          <h3>核心功能</h3>
          <ul className="about-features">
            <li>资源管理：7 类资源的上传、审核与分发</li>
            <li>菜单与布局：自定义客户端菜单与界面布局</li>
            <li>游戏版本与补丁管理：zip 补丁上传、预约生效与下发</li>
            <li>门店授权与运营报表：机位 / 模块授权、流水与上座率统计</li>
            <li>远程运维状态监控：门店服务端健康心跳与告警中心</li>
          </ul>
          <h3>关于我们</h3>
          <p className="about-desc">
            公司全称：杭州三子叶科技有限公司<br />
            英文标识：3ziye<br />
            官网：<a href="https://3ziye.com" target="_blank" rel="noopener">https://3ziye.com</a>
          </p>
        </div>
        <div className="about-foot">
          <button onClick={onClose}>关闭</button>
        </div>
      </div>
    </div>
  )
}
