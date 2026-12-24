import i18n from '@/lang';
import type { Esim } from '@/api/modules/esim';

const trim = (value: number) => String(Number(value.toFixed(2)));

// Shows the remaining amount; data allowances come in MB.
export const formatAmount = (usage: Esim.Usage) => {
    if (usage.unlimited) return i18n.global.t('esim.unlimited');
    if (usage.unit === 'MB') {
        return usage.remain >= 1024 ? `${trim(usage.remain / 1024)} GB` : `${trim(usage.remain)} MB`;
    }
    const unit = ['minute', 'sms'].includes(usage.unit) ? i18n.global.t('esim.' + usage.unit) : usage.unit;
    return `${trim(usage.remain)} ${unit}`.trim();
};
