// 演示用合成数据：与私有账单无关，仅用于 Mock 流程演练。
// 金额：账户 balance / 统计 amount 等为字符串，交易 sourceAmount/destinationAmount 为数字（分）。
// 枚举：CategoryType Income=1/Expense=2/Transfer=3；TransactionType ModifyBalance=1/Income=2/Expense=3/Transfer=4。

const NOW = Math.floor(Date.now() / 1000);

export const accounts = [
    { id: '11', name: '储蓄卡', parentId: '0', category: 0, type: 0, icon: 'mdi-bank', iconType: 0, color: '#1E88E5', currency: 'CNY', balance: '600.00', comment: '', displayOrder: 0, hidden: false },
    { id: '12', name: '零钱', parentId: '0', category: 0, type: 0, icon: 'mdi-wallet', iconType: 0, color: '#43A047', currency: 'CNY', balance: '90.00', comment: '', displayOrder: 1, hidden: false },
    { id: '13', name: '券商', parentId: '0', category: 0, type: 0, icon: 'mdi-chart-line', iconType: 0, color: '#8E24AA', currency: 'CNY', balance: '0.00', comment: '', displayOrder: 2, hidden: false },
];

// 分类：按 CategoryType 键控（"1"=income, "2"=expense, "3"=transfer）
export const categoriesByType = {
    '1': [
        { id: '201', name: '退款', parentId: '0', type: 1, icon: 'mdi-undo', iconType: 0, color: '#43A047', comment: '', displayOrder: 0, hidden: false },
    ],
    '2': [
        { id: '301', name: '餐饮', parentId: '0', type: 2, icon: 'mdi-food', iconType: 0, color: '#E53935', comment: '', displayOrder: 0, hidden: false },
        { id: '302', name: '购物', parentId: '0', type: 2, icon: 'mdi-cart', iconType: 0, color: '#FB8C00', comment: '', displayOrder: 1, hidden: false },
    ],
    '3': [],
};

export const tags = [];

// 每个来源类型的合成解析元数据（演示用：mock 不真解析文件，只返回与来源匹配的示例结果）
const nowDate = new Date((NOW + 8 * 3600) * 1000);
const monthLabel = `${nowDate.getUTCFullYear()}-${String(nowDate.getUTCMonth() + 1).padStart(2, '0')}`;
export const fileMeta = {
    savings: { range: `${monthLabel} 全月`, count: 12, total: '-420.00' },
    card: { range: `${monthLabel} 全月`, count: 8, total: '-180.00' },
    wechat: { range: `${monthLabel} 全月`, count: 6, total: '-95.00' },
    alipay: { range: `${monthLabel} 全月`, count: 5, total: '-35.00' },
};

// 预览事件：四组（new 新增 / merge 合并 / question 存疑 / ignore 忽略）
export const previewEvents = [
    {
        eventId: 'ev-pay', group: 'new', time: NOW - 7200, source: 'wechat',
        description: '组合支付 75（储蓄卡 50 + 零钱 25）', amount: -7500, accountId: '11', categoryId: '302', confidence: 95,
        components: [
            { accountId: '11', categoryId: '302', sourceAmount: -5000 },
            { accountId: '12', categoryId: '302', sourceAmount: -2500 },
        ],
    },
    {
        eventId: 'ev-refund', group: 'new', time: NOW - 6000, source: 'alipay',
        description: '退款 20（回到零钱）', amount: 2000, accountId: '12', categoryId: '201', confidence: 90,
        components: [{ accountId: '12', categoryId: '201', sourceAmount: 2000 }],
    },
    {
        eventId: 'ev-transfer', group: 'ignore', time: NOW - 5000, source: 'savings',
        description: '投资本金转账（储蓄卡 → 券商）', amount: 0, accountId: '11', categoryId: '0', confidence: 99,
        reason: '内部转账不计收支，默认忽略',
        components: [
            { accountId: '11', sourceAmount: -100000, destinationAccountId: '13' },
            { accountId: '13', sourceAmount: 100000, destinationAccountId: '11' },
        ],
    },
    {
        eventId: 'ev-manual', group: 'merge', time: NOW - 4000, source: 'card',
        description: '已有手记补证（书店 30）', amount: -3000, accountId: '11', categoryId: '302', confidence: 100,
        components: [{ accountId: '11', categoryId: '302', sourceAmount: -3000, reused: true }],
    },
    {
        eventId: 'ev-unknown', group: 'question', time: NOW - 3000, source: 'wechat',
        description: '未知商户 45，待裁决', amount: -4500, accountId: '11', categoryId: '0', confidence: 30,
        reason: '商户无法识别',
        components: [{ accountId: '11', categoryId: '0', sourceAmount: -4500 }],
    },
];

// 提交后落到"原生账本"的交易（由 commit 写入，供交易列表/详情回读）
const baseTime = NOW - 7200;
export const eventTransactions = {
    'ev-pay': [
        transactionOf(901, '11', '302', 3, baseTime, -5000),
        transactionOf(902, '12', '302', 3, baseTime + 1, -2500),
    ],
    'ev-refund': [
        transactionOf(903, '12', '201', 2, baseTime + 10, 2000),
    ],
};

function transactionOf(id, sourceAccountId, categoryId, type, time, sourceAmount) {
    return {
        id: String(id),
        timeSequenceId: String(time * 1000 + id),
        type,
        categoryId,
        time,
        utcOffset: 0,
        sourceAccountId,
        destinationAccountId: '0',
        sourceAmount,
        destinationAmount: 0,
        hideAmount: false,
        tagIds: [],
        comment: '',
        editable: true,
    };
}