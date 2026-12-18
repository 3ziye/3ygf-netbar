const VERSION = '1.0.0'

export default function About({ onClose }) {
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-card about-card" role="dialog" aria-modal="true" aria-label="关于" onClick={(e) => e.stopPropagation()}>
        <button className="about-close" onClick={onClose} aria-label="关闭">&times;</button>
        <div className="about-head">
          <img className="about-logo" src="/icons/favicon-128x128.png" alt="3ziye" />
          <div>
            <h2 className="about-title">网咖资源管理中心</h2>
            <div className="about-subtitle">IDC Console / 3ziye</div>
            <div className="about-version">版本 {VERSION}</div>
          </div>
        </div>
        <div className="about-body">
          <p className="about-desc">
            网咖资源管理中心（IDC Console）由三子叶科技出品，是面向网吧 / 网咖的一体化资源与运营管理平台。
          </p>
          <h3>核心功能</h3>
          <ul className="about-features">
            <li>资源管理：7 类资源的上传、审核与分发</li>
            <li>菜单与皮肤编辑：自定义客户端菜单与界面主题</li>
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
