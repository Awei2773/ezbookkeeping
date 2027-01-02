// 演示用合成数据：与私有账单无关，仅用于 Mock 流程演练。
// 金额：账户 balance / 统计 amount 等为字符串，交易 sourceAmount/destinationAmount 为数字（分）。
// 枚举：CategoryType Income=1/Expense=2/Transfer=3；TransactionType ModifyBalance=1/Income=2/Expense=3/Transfer=4。


export const accounts = [
    { id: '11', name: '招行储蓄卡', parentId: '0', category: 1, type: 1, icon: 'mdi-bank', iconType: 0, color: '#1E88E5', currency: 'CNY', balance: '600.00', comment: '', displayOrder: 0, hidden: false },
    { id: '12', name: '微信零钱', parentId: '0', category: 1, type: 1, icon: 'mdi-wallet', iconType: 0, color: '#43A047', currency: 'CNY', balance: '90.00', comment: '', displayOrder: 1, hidden: false },
    { id: '14', name: '支付宝余额', parentId: '0', category: 1, type: 1, icon: 'mdi-wallet', iconType: 0, color: '#039BE5', currency: 'CNY', balance: '100.00', comment: '', displayOrder: 2, hidden: false },
    { id: '13', name: '天天基金', parentId: '0', category: 7, type: 1, icon: 'mdi-chart-line', iconType: 0, color: '#8E24AA', currency: 'CNY', balance: '40.00', comment: '', displayOrder: 3, hidden: false },
    { id: '15', name: '招行信用卡', parentId: '0', category: 3, type: 1, icon: 'mdi-credit-card', iconType: 0, color: '#E53935', currency: 'CNY', balance: '360.00', comment: '', displayOrder: 4, hidden: false },
];

// 分类：按 CategoryType 键控（"1"=income, "2"=expense, "3"=transfer）
export const categoriesByType = {
    '1': [
        { id: '201', name: '退款', parentId: '0', type: 1, icon: 'mdi-undo', iconType: 0, color: '#43A047', comment: '', displayOrder: 0, hidden: false },
    ],
    '2': [
        { id: '301', name: '餐饮', parentId: '0', type: 2, icon: 'mdi-food', iconType: 0, color: '#E53935', comment: '', displayOrder: 0, hidden: false },
        { id: '302', name: '购物', parentId: '0', type: 2, icon: 'mdi-cart', iconType: 0, color: '#FB8C00', comment: '', displayOrder: 1, hidden: false },
        { id: '303', name: '日用', parentId: '0', type: 2, icon: 'mdi-cart', iconType: 0, color: '#FB8C00', comment: '', displayOrder: 2, hidden: false },
        { id: '304', name: '学习', parentId: '0', type: 2, icon: 'mdi-book', iconType: 0, color: '#8E24AA', comment: '', displayOrder: 3, hidden: false },
        { id: '305', name: '出行', parentId: '0', type: 2, icon: 'mdi-train', iconType: 0, color: '#1E88E5', comment: '', displayOrder: 4, hidden: false },
        { id: '306', name: '待分类', parentId: '0', type: 2, icon: 'mdi-help', iconType: 0, color: '#9E9E9E', comment: '', displayOrder: 5, hidden: false },
    ],
    '3': [
        { id: '401', name: '投资', parentId: '0', type: 3, icon: 'mdi-swap-horizontal', iconType: 0, color: '#8E24AA', comment: '', displayOrder: 0, hidden: false },
    ],
};

export const tags = [];
