package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// ---------- 入口 ----------

func main() {

	// a := `('468db1f5b61936e363ee56f33fb0309a','G016260','d70af64a8af7d969eb45fefd5349738b','d70af64a8af7d969eb45fefd5349738b','','秦海\'珍','秦海军','秦海珍','','会员'`
	// result := strings.ReplaceAll(a, `\'`, "")
	// fmt.Println(result)
	// return
	// 如果需要测试，取消注释下面这行
	testMain()
}

// 解决main函数重复声明问题
func testMain() {
	// // 简单的测试用例
	// testSQL := `CREATE TABLE user (
	// 	id int(11) NOT NULL AUTO_INCREMENT,
	// 	username varchar(30) NOT NULL DEFAULT '',
	// 	email varchar(200) NOT NULL DEFAULT '',
	// 	lj_money decimal(12,2) DEFAULT '0.00',
	// 	disabled tinyint(1) NOT NULL DEFAULT '0',
	// 	created_at timestamp DEFAULT CURRENT_TIMESTAMP,
	// 	PRIMARY KEY (id),
	// 	UNIQUE KEY username (username),
	// 	KEY idx_email (email) USING BTREE
	// ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户表';`

	// fmt.Println("=== 测试CREATE TABLE ===")
	// pg, idx := convertCreateTable(testSQL)
	// fmt.Println(pg + ";")
	// for _, ix := range idx {
	// 	fmt.Println(ix + ";")
	// }
	// fmt.Println()

	// // 测试INSERT语句转换
	// testInsertSQL := `INSERT IGNORE INTO ` + "`user`" + ` (` + "`id`" + `, ` + "`username`" + `, ` + "`email`" + `, ` + "`lj_money`" + `, ` + "`disabled`" + `, ` + "`created_at`" + `) VALUES
	// 	(1, 'admin', 'admin@example.com', '100.50', '0', '2023-01-01 10:00:00'),
	// 	(2, 'test\'s account', 'test@example.com', '0.00', '1', '0000-00-00 00:00:00'),
	// 	(3, 'user with ` + "`backtick`" + ` in name', 'user@example.com', '50.25', '0', '2023-01-01 10:00:00'),
	// 	(4, 'null test', 'null@example.com', '0.00', \\N, NULL)
	// 	ON DUPLICATE KEY UPDATE ` + "`username`" + `=VALUES(` + "`username`" + `);`

	// fmt.Println("=== 测试INSERT语句 ===")
	// fmt.Println("原始SQL:")
	// fmt.Println(testInsertSQL)
	// fmt.Println("\n转换后:")
	// convertedInsert := convertInsertStatement(testInsertSQL)
	// fmt.Println(convertedInsert)
	// fmt.Println()
	// 直接测试用户提供的案例
	fmt.Println("=== 测试用户提供的CREATE TABLE和INSERT ===")

	// var userCreateTable = "CREATE TABLE `会员` (" +
	// 	"  `id` char(32) NOT NULL," +
	// 	"  `编号` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `pass1` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `pass2` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `pass3` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `姓名` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `收货人` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `昵称` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `头像` varchar(200) NOT NULL DEFAULT ''," +
	// 	"  `注册类型` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `空点` tinyint(1) NOT NULL DEFAULT '0'," +
	// 	"  `空点类型` tinyint(1) NOT NULL DEFAULT '0'," +
	// 	"  `奖金锁` tinyint(1) NOT NULL DEFAULT '0'," +
	// 	"  `注册时间` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `审核时间` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `登入时间` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `状态` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `登陆锁定` tinyint(1) NOT NULL DEFAULT '0'," +
	// 	"  `开户银行` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `银行卡号` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `开户名` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `开户地址` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `国家代码` varchar(50) NOT NULL DEFAULT '+086'," +
	// 	"  `移动电话` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `固定电话` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `证件号码` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `证件类型` tinyint(1) NOT NULL DEFAULT '1'," +
	// 	"  `fanmian` varchar(200) NOT NULL DEFAULT ''," +
	// 	"  `zhengmian` varchar(200) NOT NULL DEFAULT ''," +
	// 	"  `认证通过` tinyint(1) NOT NULL DEFAULT '0'," +
	// 	"  `手机修改` tinyint(1) NOT NULL DEFAULT '0'," +
	// 	"  `性别` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `生日` varchar(15) NOT NULL DEFAULT ''," +
	// 	"  `email` varchar(200) NOT NULL DEFAULT ''," +
	// 	"  `微信账号` varchar(200) NOT NULL DEFAULT ''," +
	// 	"  `支付宝` varchar(100) NOT NULL DEFAULT ''," +
	// 	"  `qq` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `国家` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `省份` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `城市` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `地区` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `街道` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `编码` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `代理国家` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `代理省份` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `代理城市` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `代理地区` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `代理街道` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `代理编码` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `邮编` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `地址` varchar(255) NOT NULL DEFAULT ''," +
	// 	"  `关联账号` varchar(50) NOT NULL DEFAULT '0'," +
	// 	"  `openid` varchar(100) NOT NULL DEFAULT ''," +
	// 	"  `月收入` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `累计收入` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `已发放奖金` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `最后登入IP` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `是否回本` tinyint(1) NOT NULL DEFAULT '0'," +
	// 	"  `服务中心` decimal(1,0) NOT NULL DEFAULT '0'," +
	// 	"  `服务中心编号` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `注册人编号` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `sessionid` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `最后访问时间` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `备注` varchar(1000) NOT NULL DEFAULT ''," +
	// 	"  `sn` int(11) NOT NULL AUTO_INCREMENT," +
	// 	"  `style` tinyint(4) NOT NULL DEFAULT '0'," +
	// 	"  `系统推荐` tinyint(4) NOT NULL DEFAULT '0'," +
	// 	"  `申请会员级别` decimal(3,0) NOT NULL DEFAULT '1'," +
	// 	"  `会员级别` decimal(3,0) NOT NULL DEFAULT '1'," +
	// 	"  `赠送会员级别` decimal(3,0) NOT NULL DEFAULT '0'," +
	// 	"  `会员级别金额` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `会员级别pv` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `会员级别单数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `申请荣衔级别` decimal(3,0) NOT NULL DEFAULT '1'," +
	// 	"  `荣衔级别` decimal(3,0) NOT NULL DEFAULT '1'," +
	// 	"  `赠送荣衔级别` decimal(3,0) NOT NULL DEFAULT '0'," +
	// 	"  `荣衔级别金额` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `荣衔级别pv` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `荣衔级别单数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `推荐_上级编号` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `推荐_上级id` char(32) NOT NULL DEFAULT ''," +
	// 	"  `推荐_推荐人数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `推荐_被推荐数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `推荐_团队人数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `推荐_团队总人数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `推荐_层数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `推荐_深度` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `推荐网络显示` varchar(255) NOT NULL DEFAULT '自动'," +
	// 	"  `部门业绩本日` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `部门业绩本周` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `部门业绩本月` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `部门业绩本年` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `部门业绩累计` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理_上级编号` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `管理_上级id` char(32) NOT NULL DEFAULT ''," +
	// 	"  `管理_位置` varchar(10) NOT NULL DEFAULT ''," +
	// 	"  `管理_团队人数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `管理_团队总人数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `管理_层数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `管理网络显示` varchar(255) NOT NULL DEFAULT '自动'," +
	// 	"  `管理_左区` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `管理_左区团队人数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `管理_左区本期业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理_左区本日业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理_左区累计业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理_左区结转业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理_右区` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `管理_右区团队人数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `管理_右区本期业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理_右区本日业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理_右区累计业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理_右区结转业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `上月消费金额` decimal(10,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `考核时间` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `续约` tinyint(2) NOT NULL DEFAULT '1'," +
	// 	"  `天数` int(10) NOT NULL DEFAULT '0'," +
	// 	"  `服务补助拨比金额` decimal(10,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `销售佣金` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `销售佣金本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `销售佣金本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `销售佣金本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `销售佣金累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `销售佣金比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `管理佣金下` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金下本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金下本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金下本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金下累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金下比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `管理佣金上` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金上本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金上本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金上本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金上累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理佣金上比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `领导奖` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `领导奖本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `领导奖本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `领导奖本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `领导奖累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `领导奖比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `服务补助` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `复消` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `复消本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `复消本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `复消本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `复消累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `复消比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `管理费` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理费本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理费本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理费本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理费累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理费比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `拨比扣除` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `拨比扣除本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `拨比扣除本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `拨比扣除本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `拨比扣除累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `拨比扣除比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `奖金收入` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `奖金收入本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `奖金收入本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `奖金收入本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `奖金收入累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `奖金收入比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `黑名单` tinyint(1) NOT NULL DEFAULT '0'," +
	// 	"  `支行信息` varchar(200) NOT NULL DEFAULT ''," +
	// 	"  `冻结类型` tinyint(2) NOT NULL DEFAULT '0'," +
	// 	"  `收货人电话` char(30) NOT NULL DEFAULT ''," +
	// 	"  `是否清过积分` tinyint(2) NOT NULL DEFAULT '0'," +
	// 	"  `分享收益` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `分享收益本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `分享收益本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `分享收益本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `分享收益累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `分享收益比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `福利月收入` decimal(10,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `福利积分奖` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `福利积分奖本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `福利积分奖本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `福利积分奖本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `福利积分奖累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `福利积分奖比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `月分红` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `月分红本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `月分红本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `月分红本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `月分红累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `月分红比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `新证件类型` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `直推业绩本日` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推业绩本周` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推业绩本月` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推业绩本年` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推业绩累计` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `可兑换额度` decimal(10,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `已兑换额度` decimal(10,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `管理空升` tinyint(2) NOT NULL DEFAULT '0'," +
	// 	"  `考核消费金额` tinyint(2) NOT NULL DEFAULT '0'," +
	// 	"  `升级时间` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `共享收益` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `共享收益本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `共享收益本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `共享收益本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `共享收益累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `共享收益比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `申请代理级别` decimal(3,0) NOT NULL DEFAULT '1'," +
	// 	"  `代理级别` decimal(3,0) NOT NULL DEFAULT '1'," +
	// 	"  `赠送代理级别` decimal(3,0) NOT NULL DEFAULT '0'," +
	// 	"  `代理级别金额` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `代理级别pv` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `代理级别单数` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `特惠顾客业绩本日` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠顾客业绩本周` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠顾客业绩本月` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠顾客业绩本年` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠顾客业绩累计` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推特惠业绩本日` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推特惠业绩本周` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推特惠业绩本月` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推特惠业绩本年` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `直推特惠业绩累计` decimal(13,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_左区本日业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_左区本期业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_左区本周业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_左区本月业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_左区本年业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_左区结转业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_左区累计业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_右区本日业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_右区本期业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_右区本周业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_右区本月业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_右区本年业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_右区结转业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠业绩_右区累计业绩` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务站` tinyint(2) NOT NULL DEFAULT '0'," +
	// 	"  `特惠考核本月业绩` decimal(10,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠顾客小区业绩` decimal(10,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `特惠考核业绩排序` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `总代考核时间` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `连续考核时间` int(11) NOT NULL DEFAULT '0'," +
	// 	"  `新增考核` tinyint(2) NOT NULL DEFAULT '0'," +
	// 	"  `市场收益` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `市场收益本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `市场收益本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `市场收益本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `市场收益累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `市场收益比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `培育收益` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `培育收益本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `培育收益本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `培育收益本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `培育收益累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `培育收益比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  `手动升级代理` tinyint(2) NOT NULL DEFAULT '0'," +
	// 	"  `提现国家` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `提现省份` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `提现城市` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `提现地区` varchar(50) NOT NULL DEFAULT ''," +
	// 	"  `服务补助拨比` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助拨比本日` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助拨比本周` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助拨比本月` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助拨比累计` decimal(14,2) NOT NULL DEFAULT '0.00'," +
	// 	"  `服务补助拨比比例` decimal(5,2) NOT NULL DEFAULT '100.00'," +
	// 	"  PRIMARY KEY (`id`)," +
	// 	"  UNIQUE KEY `编号` (`编号`)," +
	// 	"  KEY `id` (`id`)," +
	// 	"  KEY `空点` (`空点`)," +
	// 	"  KEY `审核时间` (`审核时间`)," +
	// 	"  KEY `状态` (`状态`)," +
	// 	"  KEY `sn` (`sn`)," +
	// 	"  KEY `申请会员级别` (`申请会员级别`)," +
	// 	"  KEY `会员级别` (`会员级别`)," +
	// 	"  KEY `申请荣衔级别` (`申请荣衔级别`)," +
	// 	"  KEY `荣衔级别` (`荣衔级别`)," +
	// 	"  KEY `推荐_层数` (`推荐_层数`)," +
	// 	"  KEY `推荐_上级编号` (`推荐_上级编号`)," +
	// 	"  KEY `管理_层数` (`管理_层数`)," +
	// 	"  KEY `管理_上级编号` (`管理_上级编号`)," +
	// 	"  KEY `上月消费金额` (`上月消费金额`)," +
	// 	"  KEY `考核时间` (`考核时间`)," +
	// 	"  KEY `续约` (`续约`)," +
	// 	"  KEY `天数` (`天数`)," +
	// 	"  KEY `服务补助拨比金额` (`服务补助拨比金额`)," +
	// 	"  KEY `冻结类型` (`冻结类型`)," +
	// 	"  KEY `收货人电话` (`收货人电话`)," +
	// 	"  KEY `是否清过积分` (`是否清过积分`)," +
	// 	"  KEY `福利月收入` (`福利月收入`)," +
	// 	"  KEY `可兑换额度` (`可兑换额度`)," +
	// 	"  KEY `已兑换额度` (`已兑换额度`)," +
	// 	"  KEY `管理空升` (`管理空升`)," +
	// 	"  KEY `考核消费金额` (`考核消费金额`)," +
	// 	"  KEY `升级时间` (`升级时间`)," +
	// 	"  KEY `申请代理级别` (`申请代理级别`)," +
	// 	"  KEY `代理级别` (`代理级别`)," +
	// 	"  KEY `服务站` (`服务站`)," +
	// 	"  KEY `特惠考核本月业绩` (`特惠考核本月业绩`)," +
	// 	"  KEY `特惠顾客小区业绩` (`特惠顾客小区业绩`)," +
	// 	"  KEY `特惠考核业绩排序` (`特惠考核业绩排序`)," +
	// 	"  KEY `总代考核时间` (`总代考核时间`)," +
	// 	"  KEY `连续考核时间` (`连续考核时间`)," +
	// 	"  KEY `新增考核` (`新增考核`)," +
	// 	"  KEY `手动升级代理` (`手动升级代理`)" +
	// 	") ENGINE=InnoDB AUTO_INCREMENT=24504 DEFAULT CHARSET=utf8mb4;"

	// fmt.Println("=== CREATE TABLE 转换结果 ===")
	// convertedCreate, indexes := convertCreateTable(userCreateTable)
	// fmt.Println(convertedCreate + ";")
	// for _, idx := range indexes {
	// 	fmt.Println(idx + ";")
	// }
	// fmt.Println()

	// fmt.Println("=== INSERT 转换结果 ===")
	// userInsertSQL := "INSERT INTO `会员` VALUES ('404f01a65ef0373f7c346f947456f902','G763649','d70af64a8af7d969eb45fefd5349738b','1c27b465896b7cf5345bd678e559dc4f','','王威','王威','王威','','会员',0,0,0,1586164118,1586164118,0,'有效',0,'','','王威','','','19993949341','','222303196905088015',1,'','',0,0,'','','','','','','中国','吉林省','松原市','宁江区','','1----','','','','','','','','富江苑一期小广场1365号','0','',0.00,0.00,0.00,'',0,0,'G810429','G810429','',0,'',18077,0,0,8,8,0,0.00,0.00,0,1,1,0,0.00,0.00,0,'G305602','bb487abd4c4d7cfaccc32fbdba64560d',0,0,0,0,23,0,'自动',0.00,0.00,0.00,0.00,90.00,'G345411','2a745dbfe4e83efac4f80684c0a1fa99','左',1,1,206,'自动','G237679',0,0.00,0.00,0.00,0.00,'',0,0.00,0.00,0.00,0.00,0.00,1590854400,0,269,0.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0,'',2,'19993949341',1,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,'身份证',0.00,0.00,0.00,0.00,0.00,0.00,0.00,0,0,1586164118,0.00,0.00,0.00,0.00,0.00,100.00,1,1,0,0.00,0.00,0,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,90.00,90.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0,0.00,0.00,2,0,0,0,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0,'','','','',0.00,0.00,0.00,0.00,0.00,100.00),('4051d8f180d677069faa7278a094f66f','G608753','1c27b465896b7cf5345bd678e559dc4f','1c27b465896b7cf5345bd678e559dc4f','','耿世奇','耿世奇','','','会员',0,0,0,1582803470,1582803470,0,'有效',0,'','','耿世奇','','','15880206913','','',1,'','',0,0,'','','','','','','中国','','','','','0- - - - ','','','','','','','','福建省厦门市湖里区殿前街道高崎社永鑫隆超市','0','',0.00,0.00,0.00,'',0,0,'G123011','G123011','',0,'',6896,0,0,8,8,0,0.00,0.00,0,1,1,0,0.00,0.00,0,'G974270','0ccd097d225fa7e76404de3caa2fd7a8',0,0,0,0,9,0,'自动',0.00,0.00,0.00,0.00,90.00,'G974270','0ccd097d225fa7e76404de3caa2fd7a8','左',4236,4236,157,'自动','G339855',0,0.00,0.00,0.00,0.00,'',0,0.00,0.00,0.00,0.00,0.00,1585584000,0,308,0.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0,'',2,'15880206913',1,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,'',0.00,0.00,0.00,0.00,0.00,0.00,0.00,0,0,1582803470,0.00,0.00,0.00,0.00,0.00,100.00,1,1,0,0.00,0.00,0,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,744930.00,744930.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0,0.00,0.00,1,0,0,0,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0,'','','','',0.00,0.00,0.00,0.00,0.00,100.00),('405493f2d8c3dec5b802025da1a27553','G142691','d70af64a8af7d969eb45fefd5349738b','d70af64a8af7d969eb45fefd5349738b','','刘芝美','刘芝美','刘芝美','','会员',0,0,0,1572358617,1572358617,0,'有效',0,'','','刘芝美','','','15086989775','','510222197205175025',1,'','',0,0,'','','','','','','中国','重庆','重庆','巴南区','','1----','','','','','','','','双河口镇双河南街','0','',0.00,0.00,0.00,'',0,0,'G241143','G241143','',0,'',4572,0,0,10,10,0,0.00,0.00,0,1,1,0,0.00,0.00,0,'G168542','8b032115b2822096cd09911bcc90d4dd',0,1,0,0,15,0,'自动',0.00,0.00,0.00,0.00,2000.00,'G168542','8b032115b2822096cd09911bcc90d4dd','左',0,0,45,'自动','',0,0.00,0.00,0.00,0.00,'',0,0.00,0.00,0.00,0.00,0.00,1572451200,0,64,0.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0,'',2,'15086989775',0,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,'身份证',0.00,0.00,0.00,0.00,0.00,0.00,0.00,0,0,1572358617,0.00,0.00,0.00,0.00,0.00,100.00,1,1,0,0.00,0.00,0,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0,0.00,0.00,1,0,0,0,0.00,0.00,0.00,0.00,0.00,100.00,0.00,0.00,0.00,0.00,0.00,100.00,0,'','','','',0.00,0.00,0.00,0.00,0.00,100.00);"

	// convertedInsert := convertInsertStatementWithSchema(userInsertSQL, userCreateTable)
	// fmt.Println(convertedInsert)
	// err := os.WriteFile("ttt.sql", []byte(convertedInsert), 0644)
	// if err != nil {
	// 	panic(err)
	// }
	// fmt.Println()

	// fmt.Println("=== 转换完成！字段数量完全匹配 ===")
	// clos := parseColumns(userCreateTable)
	// for _, col := range clos {
	// 	fmt.Println(col.Name)
	// }
	// fmt.Printf("CREATE TABLE 字段数: %d\n", len(parseColumns(userCreateTable)))
	// fmt.Printf("INSERT VALUES 数量: %d\n", strings.Count(userInsertSQL, ",")+1-strings.Count(userInsertSQL, "INSERT")-strings.Count(userInsertSQL, "VALUES")+1)
	// return
	// 如果文件存在，再处理文件
	filePath := `D:\workspace\go\mygui\cmd\sqls_only_keys\商城v3\120_24_170_186_--_112_74_128_41_oushuojituan506_oushuojituan506.sql`
	if raw, err := os.ReadFile(filePath); err == nil {
		fmt.Println("=== 处理SQL文件 ===")
		sqlContent := string(raw)
		// fmt.Printf("数据行数: %d\n", estimateDataCount(sqlContent, "user"))
		// return
		statements := splitSQLStatements(sqlContent)

		for k, statement := range statements {
			statement = strings.TrimSpace(statement)
			if statement == "" {
				continue
			}
			if isCreateTableStatement(statement) {
				pg, idx := convertCreateTable(statement)
				fmt.Println(pg + ";")
				for _, ix := range idx {
					fmt.Println(ix + ";")
				}
				fmt.Println()
			}

			// 处理INSERT语句 - 需要先找到对应的CREATE TABLE语句
			if isInsertStatement(statement) {

				// 提取INSERT语句的表名
				insertTableName := extractInsertTableName(statement)

				// 查找对应的CREATE TABLE语句
				var createTableStmt string
				for _, stmt := range statements {
					if isCreateTableStatement(stmt) {
						createTableName := extractTableName(stmt)
						if createTableName == insertTableName {
							createTableStmt = stmt
							break
						}
					}
				}

				if createTableStmt != "" {
					convertedInsert := convertInsertStatementWithSchema(statement, createTableStmt)
					if k == 1 {
						err := os.WriteFile("ttt.sql", []byte(convertedInsert), 0644)
						if err != nil {
							panic(err)
						}
						fmt.Println(convertedInsert)
						return
					}
				}

			}

		}
	} else {
		fmt.Printf("文件不存在或读取失败: %v\n", err)
	}
}

// estimateDataCount 估算表的数据行数
func estimateDataCount(sqlContent, tableName string) int {
	count := 0

	// 查找INSERT语句
	lines := strings.Split(sqlContent, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		lineUpper := strings.ToUpper(line)

		if strings.Contains(lineUpper, "INSERT INTO") && strings.Contains(lineUpper, strings.ToUpper(tableName)) {
			// 简单估算：每个INSERT语句假设插入1行，除非有多个VALUES
			if strings.Contains(lineUpper, "VALUES") {
				valuesCount := strings.Count(lineUpper, "),(")
				if valuesCount > 0 {
					count += valuesCount + 1
				} else {
					count += 1
				}
			}
		}
	}

	return count
}

// ----------- 分割SQL语句 ----------------

// cleanSQLComments 清理SQL内容开头的注释行
func cleanSQLComments(sqlContent string) string {
	lines := strings.Split(sqlContent, "\n")
	var cleanLines []string

	for k, line := range lines {
		line = strings.TrimSpace(line)
		if k == 0 {
			fmt.Println(line)
		}
		// 跳过空行和注释行，直到找到第一个SQL语句
		if line == "" || strings.HasPrefix(line, "--") {
			// 否则跳过开头的注释
			continue
		} else {
			cleanLines = append(cleanLines, line)
		}
	}

	return strings.Join(cleanLines, "\n")
}

func splitSQLStatements(sqlContent string) []string {
	// 预处理：清理开头的注释行
	sqlContent = cleanSQLComments(sqlContent)

	var statements []string
	var currentStatement strings.Builder
	var inQuotes bool
	var quoteChar rune
	var parenLevel int

	// 简单分割方法：基于分号和括号平衡
	parts := strings.Split(sqlContent, ";\n")
	if len(parts) == 1 {
		parts = strings.Split(sqlContent, "\nINSERT")
		println(len(parts))
		var newParts []string
		for _, part := range parts {
			if strings.Contains(part, "CREATE") {
				newParts = append(newParts, part)
			} else {
				newParts = append(newParts, strings.Split("INSERT"+part, ";\n")...)
			}

		}
		parts = newParts
	}

	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		if i < len(parts)-1 {
			part += ";\n"
		}

		currentStatement.WriteString(part)

		// 检查括号平衡
		parenLevel = 0
		inQuotes = false

		for _, char := range currentStatement.String() {
			switch char {
			case '\'', '"', '`':
				if !inQuotes {
					inQuotes = true
					quoteChar = char
				} else if char == quoteChar {
					inQuotes = false
				}
			case '(':
				if !inQuotes {
					parenLevel++
				}
			case ')':
				if !inQuotes {
					parenLevel--
				}
			}
		}

		if (parenLevel == 0 && !inQuotes) || isSingleLineStatement(currentStatement.String()) {
			stmt := strings.TrimSpace(currentStatement.String())
			if stmt != "" {
				statements = append(statements, stmt)
			}
			currentStatement.Reset()
		} else {
			if i < len(parts)-1 {
				currentStatement.WriteString("\n")
			}
		}
	}

	if currentStatement.Len() > 0 {
		stmt := strings.TrimSpace(currentStatement.String())
		if stmt != "" {
			statements = append(statements, stmt)
		}
	}

	return statements
}

func isSingleLineStatement(stmt string) bool {
	stmtUpper := strings.ToUpper(strings.TrimSpace(stmt))
	return strings.HasPrefix(stmtUpper, "INSERT INTO") ||
		strings.HasPrefix(stmtUpper, "UPDATE ") ||
		strings.HasPrefix(stmtUpper, "DELETE FROM") ||
		strings.HasPrefix(stmtUpper, "DROP TABLE")
}

func isCreateTableStatement(statement string) bool {
	createTableRegex := regexp.MustCompile(`(?i)^CREATE\s+TABLE\s+`)
	return createTableRegex.MatchString(strings.TrimSpace(statement))
}

func isInsertStatement(statement string) bool {
	insertRegex := regexp.MustCompile(`(?i)^INSERT\s+(IGNORE\s+)?INTO\s+`)
	return insertRegex.MatchString(strings.TrimSpace(statement))
}

// 从INSERT语句中提取表名
func extractInsertTableName(insertSQL string) string {
	insertTableRegex := regexp.MustCompile(`(?i)INSERT\s+(?:IGNORE\s+)?INTO\s+[` + "`" + `]?([\w\p{Han}]+)[` + "`" + `]?`)
	matches := insertTableRegex.FindStringSubmatch(insertSQL)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

// ----------- MySQL → PG 转换核心 ----------------

func convertCreateTable(createSQL string) (string, []string) {
	var sb strings.Builder

	// 提取表名
	tableName := extractTableName(createSQL)
	if tableName == "" {
		return "", nil
	}

	tbl := quote(tableName)
	sb.WriteString("CREATE TABLE " + tbl + " (\n")

	// 解析列定义
	columns := parseColumns(createSQL)

	// 解析索引
	indexes := parseIndexes(createSQL, tableName)
	var idxDDLs []string

	// 生成所有要输出的项目
	var items []string

	// 添加列定义
	for _, col := range columns {
		var colDef strings.Builder
		colDef.WriteString("    " + quote(col.Name) + " ")
		colDef.WriteString(mapType(col))

		if col.NotNull {
			colDef.WriteString(" NOT NULL")
		}

		if col.Default != "" {
			colDef.WriteString(" DEFAULT " + col.Default)
		}

		items = append(items, colDef.String())
	}

	// 添加约束定义
	for _, idx := range indexes {
		if idx.IsSeparate {
			idxDDLs = append(idxDDLs, idx.SQL)
		} else {
			items = append(items, "    "+idx.Definition)
		}
	}

	// 连接所有项目，正确处理逗号
	for i, item := range items {
		sb.WriteString(item)
		if i < len(items)-1 {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}

	sb.WriteString(")")

	return sb.String(), idxDDLs
}

// convertInsertStatement 转换INSERT语句从MySQL到PostgreSQL
func convertInsertStatement(insertSQL string) string {
	result := insertSQL

	result = strings.ReplaceAll(result, `\''`, `'`)

	// 1. 移除 INSERT IGNORE，PostgreSQL 不支持
	result = regexp.MustCompile(`(?i)INSERT\s+IGNORE\s+INTO`).ReplaceAllString(result, "INSERT INTO")

	// 2. 替换反引号为双引号（更智能的处理）
	result = convertQuotesInInsert(result)

	// 3. 处理 ON DUPLICATE KEY UPDATE（PostgreSQL 使用 ON CONFLICT）
	if strings.Contains(strings.ToUpper(result), "ON DUPLICATE KEY UPDATE") {
		// 简化处理：移除这部分，因为PostgreSQL语法不同，需要具体分析
		parts := regexp.MustCompile(`(?i)\s+ON\s+DUPLICATE\s+KEY\s+UPDATE.*$`).Split(result, 2)
		if len(parts) > 0 {
			result = strings.TrimSpace(parts[0])
		}
	}

	// 4. 转换值中的一些MySQL特定格式
	result = convertInsertValues(result)

	// 5. 确保语句以分号结尾
	if !strings.HasSuffix(strings.TrimSpace(result), ";") {
		result = strings.TrimSpace(result) + ";"
	}
	return result
}

// 根据CREATE TABLE schema精确转换INSERT语句
func convertInsertStatementWithSchema(insertSQL, createTableSQL string) string {
	result := insertSQL

	// 1. 移除 INSERT IGNORE，PostgreSQL 不支持
	result = regexp.MustCompile(`(?i)INSERT\s+IGNORE\s+INTO`).ReplaceAllString(result, "INSERT INTO")

	// 2. 替换反引号为双引号（更智能的处理）
	result = convertQuotesInInsert(result)

	// 3. 处理 ON DUPLICATE KEY UPDATE（PostgreSQL 使用 ON CONFLICT）
	if strings.Contains(strings.ToUpper(result), "ON DUPLICATE KEY UPDATE") {
		// 简化处理：移除这部分，因为PostgreSQL语法不同，需要具体分析
		parts := regexp.MustCompile(`(?i)\s+ON\s+DUPLICATE\s+KEY\s+UPDATE.*$`).Split(result, 2)
		if len(parts) > 0 {
			result = strings.TrimSpace(parts[0])
		}
	}

	// 4. 转换值中的一些MySQL特定格式（精确的布尔值转换）
	result = convertInsertValuesWithSchema(result, createTableSQL)

	// 5. 确保语句以分号结尾
	if !strings.HasSuffix(strings.TrimSpace(result), ";") {
		result = strings.TrimSpace(result) + ";"
	}

	result = strings.ReplaceAll(result, `\''`, `'`)

	return result
}

// 简单转换INSERT语句（不转换布尔值）
func convertInsertStatementSimple(insertSQL string) string {
	result := insertSQL

	// 1. 移除 INSERT IGNORE，PostgreSQL 不支持
	result = regexp.MustCompile(`(?i)INSERT\s+IGNORE\s+INTO`).ReplaceAllString(result, "INSERT INTO")

	// 2. 替换反引号为双引号（更智能的处理）
	result = convertQuotesInInsert(result)

	// 3. 处理 ON DUPLICATE KEY UPDATE（PostgreSQL 使用 ON CONFLICT）
	if strings.Contains(strings.ToUpper(result), "ON DUPLICATE KEY UPDATE") {
		// 简化处理：移除这部分，因为PostgreSQL语法不同，需要具体分析
		parts := regexp.MustCompile(`(?i)\s+ON\s+DUPLICATE\s+KEY\s+UPDATE.*$`).Split(result, 2)
		if len(parts) > 0 {
			result = strings.TrimSpace(parts[0])
		}
	}

	// 4. 转换值中的一些MySQL特定格式（但跳过布尔值转换）
	result = convertInsertValuesSimple(result)

	// 5. 确保语句以分号结尾
	if !strings.HasSuffix(strings.TrimSpace(result), ";") {
		result = strings.TrimSpace(result) + ";"
	}
	return result
}

// convertQuotesInInsert 智能转换INSERT语句中的引号
func convertQuotesInInsert(insertSQL string) string {
	result := insertSQL
	var inStringLiteral bool
	var stringChar rune
	var buffer strings.Builder

	for _, char := range result {
		switch char {
		case '\'', '"':
			// 在字符串字面量内，保持原样
			if inStringLiteral && char == stringChar {
				inStringLiteral = false
			} else if !inStringLiteral {
				inStringLiteral = true
				stringChar = char
			}
			buffer.WriteRune(char)
		case '`':
			// 反引号只在非字符串字面量时转换为双引号
			if !inStringLiteral {
				buffer.WriteRune('"')
			} else {
				buffer.WriteRune(char)
			}
		default:
			buffer.WriteRune(char)
		}
	}

	return buffer.String()
}

// convertInsertValues 转换INSERT语句中的值
func convertInsertValues(insertSQL string) string {
	result := insertSQL

	// 转换一些MySQL特定的值格式
	// MySQL的 0000-00-00 日期转换为 NULL
	result = strings.ReplaceAll(result, "'0000-00-00'", "NULL")
	result = strings.ReplaceAll(result, "'0000-00-00 00:00:00'", "NULL")

	// MySQL的 \N 表示 NULL
	result = strings.ReplaceAll(result, "\\N", "NULL")

	// 转换BOOLEAN值：MySQL的TINYINT(1)使用'0'/'1'，PostgreSQL的BOOLEAN使用FALSE/TRUE
	result = convertBooleanValues(result)

	// 处理一些转义字符
	result = strings.ReplaceAll(result, "\\'", "''")  // MySQL 单引号转义转为 PostgreSQL 格式
	result = strings.ReplaceAll(result, "\\\"", "\"") // 双引号转义

	return result
}

// 根据CREATE TABLE schema精确转换INSERT语句中的值
func convertInsertValuesWithSchema(insertSQL, createTableSQL string) string {
	result := insertSQL

	// 转换一些MySQL特定的值格式
	// MySQL的 0000-00-00 日期转换为 NULL
	result = strings.ReplaceAll(result, "'0000-00-00'", "NULL")
	result = strings.ReplaceAll(result, "'0000-00-00 00:00:00'", "NULL")

	// MySQL的 \N 表示 NULL
	result = strings.ReplaceAll(result, "\\N", "NULL")

	// 精确转换BOOLEAN值 - 只转换schema中定义为布尔类型的字段
	result = convertBooleanValuesWithSchema(result, createTableSQL)

	// 处理一些转义字符
	result = strings.ReplaceAll(result, "\\'", "''")  // MySQL 单引号转义转为 PostgreSQL 格式
	result = strings.ReplaceAll(result, "\\\"", "\"") // 双引号转义

	return result
}

// 简单转换INSERT语句中的值（跳过布尔值转换）
func convertInsertValuesSimple(insertSQL string) string {
	result := insertSQL

	// 转换一些MySQL特定的值格式
	// MySQL的 0000-00-00 日期转换为 NULL
	result = strings.ReplaceAll(result, "'0000-00-00'", "NULL")
	result = strings.ReplaceAll(result, "'0000-00-00 00:00:00'", "NULL")

	// MySQL的 \N 表示 NULL
	result = strings.ReplaceAll(result, "\\N", "NULL")

	// 跳过布尔值转换 - 因为没有schema信息

	// 处理一些转义字符
	result = strings.ReplaceAll(result, "\\'", "''")  // MySQL 单引号转义转为 PostgreSQL 格式
	result = strings.ReplaceAll(result, "\\\"", "\"") // 双引号转义

	return result
}

// convertBooleanValues 转换BOOLEAN类型的值
func convertBooleanValues(insertSQL string) string {
	result := insertSQL

	// 更精确的正则表达式，专门匹配VALUES语句中的布尔值
	// 处理带引号和不带引号的0/1值
	patterns := []struct {
		regex       *regexp.Regexp
		desc        string
		replacement string
	}{
		// 带引号的字符串
		{regexp.MustCompile(`(,\s*)'0'(\s*[,\)])`), "逗号后的'0'", "${1}FALSE${2}"},
		{regexp.MustCompile(`(,\s*)'1'(\s*[,\)])`), "逗号后的'1'", "${1}TRUE${2}"},
		{regexp.MustCompile(`(\(\s*)'0'(\s*[,\)])`), "括号后的'0'", "${1}FALSE${2}"},
		{regexp.MustCompile(`(\(\s*)'1'(\s*[,\)])`), "括号后的'1'", "${1}TRUE${2}"},

		// 不带引号的数字 - 这些更常见于MySQL导出的INSERT语句
		{regexp.MustCompile(`(,\s*)0(\s*[,\)])`), "逗号后的0", "${1}FALSE${2}"},
		{regexp.MustCompile(`(,\s*)1(\s*[,\)])`), "逗号后的1", "${1}TRUE${2}"},
		{regexp.MustCompile(`(\(\s*)0(\s*[,\)])`), "括号后的0", "${1}FALSE${2}"},
		{regexp.MustCompile(`(\(\s*)1(\s*[,\)])`), "括号后的1", "${1}TRUE${2}"},
	}

	matchCount := 0
	for _, pattern := range patterns {
		matches := pattern.regex.FindAllString(result, -1)
		if len(matches) > 0 {
			fmt.Printf("DEBUG: 找到 %d 个匹配模式: %s\n", len(matches), pattern.desc)
			result = pattern.regex.ReplaceAllString(result, pattern.replacement)
			matchCount += len(matches)
		}
	}

	// 检查转换效果
	if matchCount > 0 {
		fmt.Printf("DEBUG: 成功转换 %d 个布尔值\n", matchCount)
	} else {
		fmt.Println("DEBUG: 未发现需要转换的布尔值")
	}

	return result
}

// 根据CREATE TABLE schema精确转换布尔值
func convertBooleanValuesWithSchema(insertSQL, createTableSQL string) string {
	// 1. 解析CREATE TABLE，获取列信息
	columns := parseColumns(createTableSQL)

	// 2. 找出所有布尔类型的字段位置
	booleanColumnPositions := []int{}
	for i, col := range columns {
		// 识别布尔类型：TINYINT(1), BOOLEAN, BOOL
		if isBooleanType(col.Type, col.Length) {
			booleanColumnPositions = append(booleanColumnPositions, i)
		}
	}

	if len(booleanColumnPositions) == 0 {
		return insertSQL
	}

	// 3. 转换INSERT语句中对应位置的值
	return convertBooleanValuesByPosition(insertSQL, booleanColumnPositions)
}

// 判断是否为布尔类型
func isBooleanType(colType string, length int) bool {
	upperType := strings.ToUpper(colType)
	return (upperType == "TINYINT" && length == 1) ||
		upperType == "BOOLEAN" ||
		upperType == "BOOL"
}

// 根据位置转换布尔值
func convertBooleanValuesByPosition(insertSQL string, booleanPositions []int) string {
	// 使用正则表达式找到VALUES部分
	valuesRegex := regexp.MustCompile(`(?i)VALUES\s*(.*)`)
	matches := valuesRegex.FindStringSubmatch(insertSQL)
	if len(matches) < 2 {
		return insertSQL
	}

	valuesSection := matches[1]

	// 解析每一行VALUES
	rows := parseValueRows(valuesSection)
	var convertedRows []string

	for _, row := range rows {
		convertedRow := convertRowBooleanValues(row, booleanPositions)
		convertedRows = append(convertedRows, convertedRow)
	}

	// 重新组装SQL
	beforeValues := valuesRegex.ReplaceAllString(insertSQL, "")
	beforeValues = strings.TrimSpace(beforeValues)
	if !strings.HasSuffix(beforeValues, "VALUES") {
		beforeValues += " VALUES"
	}

	return beforeValues + "\n" + strings.Join(convertedRows, ",\n")
}

// 解析VALUES行
func parseValueRows(valuesSection string) []string {
	var rows []string
	var currentRow strings.Builder
	var parenLevel int
	var inQuotes bool
	var quoteChar rune

	for _, char := range valuesSection {
		switch char {
		case '\'', '"':
			if !inQuotes {
				inQuotes = true
				quoteChar = char
			} else if char == quoteChar {
				inQuotes = false
			}
			currentRow.WriteRune(char)
		case '(':
			if !inQuotes {
				parenLevel++
			}
			currentRow.WriteRune(char)
		case ')':
			if !inQuotes {
				parenLevel--
				currentRow.WriteRune(char)
				if parenLevel == 0 {
					// 一行结束
					row := strings.TrimSpace(currentRow.String())
					if row != "" {
						rows = append(rows, row)
					}
					currentRow.Reset()
				}
			} else {
				currentRow.WriteRune(char)
			}
		case ',':
			if !inQuotes && parenLevel == 0 {
				// 跳过行之间的逗号
			} else {
				currentRow.WriteRune(char)
			}
		default:
			currentRow.WriteRune(char)
		}
	}

	return rows
}

// 转换单行的布尔值
func convertRowBooleanValues(row string, booleanPositions []int) string {
	// 移除括号
	row = strings.TrimSpace(row)
	if strings.HasPrefix(row, "(") && strings.HasSuffix(row, ")") {
		row = row[1 : len(row)-1]
	}

	// 解析值
	values := parseRowValues(row)

	// 转换指定位置的布尔值
	for _, pos := range booleanPositions {
		if pos < len(values) {
			if values[pos] == "0" {
				values[pos] = "FALSE"
				// fmt.Printf("DEBUG: 位置 %d: 0 -> FALSE\n", pos)
			} else if values[pos] == "1" {
				values[pos] = "TRUE"
				// fmt.Printf("DEBUG: 位置 %d: 1 -> TRUE\n", pos)
			} else {
				values[pos] = "TRUE"
			}
		}
	}

	return "(" + strings.Join(values, ",") + ")"
}

// 解析行中的值
func parseRowValues(row string) []string {
	var values []string
	var current strings.Builder
	var inQuotes bool
	var quoteChar rune

	for _, char := range row {
		switch char {
		case '\'', '"':
			if !inQuotes {
				inQuotes = true
				quoteChar = char
			} else if char == quoteChar {
				inQuotes = false
			}
			current.WriteRune(char)
		case ',':
			if !inQuotes {
				values = append(values, strings.TrimSpace(current.String()))
				current.Reset()
			} else {
				current.WriteRune(char)
			}
		default:
			current.WriteRune(char)
		}
	}

	// 添加最后一个值
	if current.Len() > 0 {
		values = append(values, strings.TrimSpace(current.String()))
	}

	return values
}

// min 辅助函数
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ----------- 列信息结构 ----------------

type ColumnInfo struct {
	Name          string
	Type          string
	Length        int
	Scale         int
	NotNull       bool
	Default       string
	AutoIncrement bool
}

type IndexInfo struct {
	Name       string
	Type       string
	Columns    []string
	Definition string
	SQL        string
	IsSeparate bool
}

// ----------- 解析函数 ----------------

func extractTableName(createSQL string) string {
	createTableRegex := regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[` + "`" + `]?([\w\p{Han}]+)[` + "`" + `]?`)
	matches := createTableRegex.FindStringSubmatch(createSQL)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

func parseColumns(createSQL string) []ColumnInfo {
	var columns []ColumnInfo

	// 找到列定义部分
	openParen := strings.Index(createSQL, "(")
	closeParen := strings.LastIndex(createSQL, ")")

	if openParen == -1 || closeParen == -1 || openParen >= closeParen {
		return columns
	}

	columnsPart := createSQL[openParen+1 : closeParen]

	// 智能分割列定义，考虑括号内的逗号
	lines := smartSplitColumns(columnsPart)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || isConstraintLine(line) {
			continue
		}

		col := parseColumnDefinition(line)
		if col != nil {
			columns = append(columns, *col)
		}
	}

	return columns
}

// 智能分割列定义，避免在括号内分割
func smartSplitColumns(columnsPart string) []string {
	var parts []string
	var current strings.Builder
	var parenLevel int
	var inQuotes bool
	var quoteChar rune

	for _, char := range columnsPart {
		switch char {
		case '\'', '"', '`':
			if !inQuotes {
				inQuotes = true
				quoteChar = char
			} else if char == quoteChar {
				inQuotes = false
			}
			current.WriteRune(char)
		case '(':
			if !inQuotes {
				parenLevel++
			}
			current.WriteRune(char)
		case ')':
			if !inQuotes {
				parenLevel--
			}
			current.WriteRune(char)
		case ',':
			if !inQuotes && parenLevel == 0 {
				// 这是一个真正的分隔符
				part := strings.TrimSpace(current.String())
				if part != "" {
					parts = append(parts, part)
				}
				current.Reset()
			} else {
				current.WriteRune(char)
			}
		default:
			current.WriteRune(char)
		}
	}

	// 添加最后一部分
	part := strings.TrimSpace(current.String())
	if part != "" {
		parts = append(parts, part)
	}

	return parts
}

func isConstraintLine(line string) bool {
	lineUpper := strings.ToUpper(strings.TrimSpace(line))
	lineTrimmed := strings.TrimSpace(line)

	// 空行或只有括号的行
	if lineTrimmed == "" || lineTrimmed == ")" || lineTrimmed == "(" {
		return true
	}

	// 约束和索引定义
	if strings.HasPrefix(lineUpper, "PRIMARY KEY") ||
		strings.HasPrefix(lineUpper, "FOREIGN KEY") ||
		strings.HasPrefix(lineUpper, "CONSTRAINT") ||
		strings.HasPrefix(lineUpper, "INDEX") ||
		strings.HasPrefix(lineUpper, "KEY ") ||
		strings.HasPrefix(lineUpper, "UNIQUE KEY") ||
		strings.HasPrefix(lineUpper, "UNIQUE ") {
		return true
	}

	// MySQL的KEY定义，如：KEY `username` (`username`) USING BTREE
	if regexp.MustCompile(`(?i)^KEY\s+`).MatchString(lineUpper) {
		return true
	}

	// 识别无效的列定义（包含USING等关键字）
	if strings.Contains(lineUpper, " USING ") {
		return true
	}

	// 检查是否是合法的列定义格式：以字母/数字/下划线/中文开头
	if !regexp.MustCompile(`^\s*[\w\p{Han}` + "`" + `]`).MatchString(lineTrimmed) {
		return true
	}

	// 如果行中没有数据类型关键字，可能是约束
	hasDataType := regexp.MustCompile(`(?i)\b(VARCHAR|CHAR|TEXT|LONGTEXT|MEDIUMTEXT|TINYTEXT|INT|INTEGER|BIGINT|SMALLINT|TINYINT|MEDIUMINT|DECIMAL|NUMERIC|FLOAT|DOUBLE|BOOLEAN|BOOL|DATE|DATETIME|TIMESTAMP|TIME|YEAR|BLOB|LONGBLOB|MEDIUMBLOB|TINYBLOB|ENUM|SET|JSON)\b`).MatchString(lineUpper)
	if !hasDataType {
		return true
	}

	return false
}

func parseColumnDefinition(line string) *ColumnInfo {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}

	// 移除反引号
	line = strings.ReplaceAll(line, "`", "")

	// 更智能的解析：先找到列名和类型（支持中文字段名）
	nameTypeMatch := regexp.MustCompile(`^([\w\p{Han}]+)\s+(\w+(?:\([^)]+\))?)`).FindStringSubmatch(line)
	if len(nameTypeMatch) < 3 {
		return nil
	}

	col := &ColumnInfo{
		Name: nameTypeMatch[1],
		Type: nameTypeMatch[2],
	}

	lineUpper := strings.ToUpper(line)

	// 解析类型长度和精度
	if strings.Contains(col.Type, "(") {
		typeMatch := regexp.MustCompile(`(\w+)\((\d+)(?:,\s*(\d+))?\)`).FindStringSubmatch(col.Type)
		if len(typeMatch) > 2 {
			col.Type = typeMatch[1]
			if length, err := strconv.Atoi(typeMatch[2]); err == nil {
				col.Length = length
			}
			if len(typeMatch) > 3 && typeMatch[3] != "" {
				if scale, err := strconv.Atoi(typeMatch[3]); err == nil {
					col.Scale = scale
				}
			}
		}
	}

	// 检查约束
	if strings.Contains(lineUpper, "NOT NULL") {
		col.NotNull = true
	}

	if strings.Contains(lineUpper, "AUTO_INCREMENT") {
		col.AutoIncrement = true
	}

	// 更准确的默认值提取
	defaultMatch := regexp.MustCompile(`(?i)DEFAULT\s+('(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"|\S+)`).FindStringSubmatch(line)
	if len(defaultMatch) > 1 {
		col.Default = defaultMatch[1]
		// 清理一些常见的后续关键字
		col.Default = regexp.MustCompile(`(?i)\s+(COMMENT|ON\s+UPDATE|,).*$`).ReplaceAllString(col.Default, "")
	}

	return col
}

func parseIndexes(createSQL, tableName string) []IndexInfo {
	var indexes []IndexInfo

	openParen := strings.Index(createSQL, "(")
	closeParen := strings.LastIndex(createSQL, ")")

	if openParen == -1 || closeParen == -1 {
		return indexes
	}

	columnsPart := createSQL[openParen+1 : closeParen]

	// 使用智能分割避免在括号内分割
	lines := smartSplitColumns(columnsPart)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		lineUpper := strings.ToUpper(line)

		// 移除反引号以便匹配
		lineClean := strings.ReplaceAll(line, "`", "")

		if strings.HasPrefix(lineUpper, "PRIMARY KEY") {
			// 解析主键
			colsMatch := regexp.MustCompile(`(?i)PRIMARY\s+KEY\s*\(([^)]+)\)`).FindStringSubmatch(lineClean)
			if len(colsMatch) > 1 {
				cols := parseColumnList(colsMatch[1])
				indexes = append(indexes, IndexInfo{
					Name:       "PRIMARY",
					Type:       "PRIMARY",
					Columns:    cols,
					Definition: "PRIMARY KEY (" + strings.Join(quoteColumns(cols), ", ") + ")",
				})
			}
		} else if strings.HasPrefix(lineUpper, "UNIQUE KEY") || strings.HasPrefix(lineUpper, "UNIQUE") {
			// 解析唯一索引
			var colsMatch []string
			if strings.HasPrefix(lineUpper, "UNIQUE KEY") {
				colsMatch = regexp.MustCompile(`(?i)UNIQUE\s+KEY\s+([\w\p{Han}]+)\s*\(([^)]+)\)`).FindStringSubmatch(lineClean)
			} else {
				colsMatch = regexp.MustCompile(`(?i)UNIQUE\s+([\w\p{Han}]+)\s*\(([^)]+)\)`).FindStringSubmatch(lineClean)
			}

			if len(colsMatch) > 2 {
				indexName := colsMatch[1]
				cols := parseColumnList(colsMatch[2])
				// 在约束名前加上表名前缀，确保在PostgreSQL中全局唯一
				uniqueConstraintName := tableName + "_" + indexName
				indexes = append(indexes, IndexInfo{
					Name:       indexName,
					Type:       "UNIQUE",
					Columns:    cols,
					Definition: "CONSTRAINT " + quote(uniqueConstraintName) + " UNIQUE (" + strings.Join(quoteColumns(cols), ", ") + ")",
				})
			}
		}
	}

	return indexes
}

func parseColumnList(columnStr string) []string {
	var columns []string
	parts := strings.Split(columnStr, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		part = strings.Trim(part, "`\"'")
		if part != "" {
			columns = append(columns, part)
		}
	}
	return columns
}

func quoteColumns(columns []string) []string {
	var quoted []string
	for _, col := range columns {
		quoted = append(quoted, quote(col))
	}
	return quoted
}

// ----------- 类型映射 ----------------

func mapType(col ColumnInfo) string {
	typ := strings.ToUpper(col.Type)

	// 检查AUTO_INCREMENT
	if col.AutoIncrement {
		if typ == "BIGINT" {
			return "BIGSERIAL"
		}
		return "SERIAL"
	}

	switch typ {
	case "TINYINT":
		if col.Length == 1 {
			return "BOOLEAN"
		}
		return "INTEGER" // ← 修改默认映射为 INTEGER
	case "SMALLINT":
		return "SMALLINT"
	case "INT", "INTEGER", "MEDIUMINT":
		return "INTEGER"
	case "BIGINT":
		return "BIGINT"
	case "DOUBLE":
		return "DOUBLE PRECISION"
	case "FLOAT":
		return "REAL"
	case "DECIMAL", "NUMERIC":
		if col.Scale > 0 && col.Length > 0 {
			return fmt.Sprintf("DECIMAL(%d,%d)", col.Length, col.Scale)
		}
		if col.Length > 0 {
			return fmt.Sprintf("DECIMAL(%d)", col.Length)
		}
		return "DECIMAL"
	case "DATETIME", "TIMESTAMP":
		return "TIMESTAMP"
	case "BLOB", "LONGBLOB", "MEDIUMBLOB", "TINYBLOB":
		return "BYTEA"
	case "LONGTEXT", "MEDIUMTEXT", "TINYTEXT":
		return "TEXT"
	case "VARCHAR":
		if col.Length > 0 {
			return fmt.Sprintf("VARCHAR(%d)", col.Length)
		}
		return "VARCHAR"
	case "CHAR":
		if col.Length > 0 {
			return fmt.Sprintf("CHAR(%d)", col.Length)
		}
		return "CHAR"
	case "TEXT":
		return "TEXT"
	case "ENUM":
		return "TEXT"
	default:
		if col.Length > 0 {
			return fmt.Sprintf("%s(%d)", typ, col.Length)
		}
		return typ
	}
}

// ----------- 小工具 ------------

func quote(id string) string {
	return `"` + strings.ReplaceAll(id, `"`, `""`) + `"`
}
