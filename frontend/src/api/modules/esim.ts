import http from '@/api';

export namespace Esim {
    export interface Usage {
        key: string;
        name: string;
        remain: number;
        total: number;
        unit: string;
        unlimited: boolean;
    }
    export interface Bundle {
        code: string;
        name: string;
        validity: string;
        expireAt: string;
        total: string;
        used: string;
        remain: string;
        data: Usage[];
        others: Usage[];
    }
    export interface Addon {
        category: string;
        name: string;
        expireAt: string;
        items: Usage[];
    }
    export interface Snapshot {
        userType: string;
        userState: string;
        balance: string;
        bundles: Bundle[];
        addons: Addon[];
    }
    export interface Info {
        id: number;
        name: string;
        mobile: string;
        status: 'new' | 'online' | 'expired';
        lastSyncAt: string | null;
        snapshot: Snapshot | null;
    }
    export interface Result {
        success: boolean;
        reason: '' | 'expired' | 'rejected' | 'network' | 'captchaExpired' | 'changePassword' | 'wrongPassword';
        message: string;
        account: Info;
    }
    export interface Form {
        id?: number;
        name: string;
        mobile: string;
        password: string;
    }
}

// The backend waits for the CTExcel site, so these outlast the default timeout.
const siteTimeout = 120000;

export const listEsim = () => http.postLocalNode<Esim.Info[]>('/core/esim/list', {});
export const createEsim = (params: Esim.Form) => http.postLocalNode<Esim.Info>('/core/esim', params);
export const updateEsim = (params: Esim.Form) => http.postLocalNode('/core/esim/update', params);
export const deleteEsim = (id: number) => http.postLocalNode('/core/esim/del', { id });
export const loadEsimCaptcha = (id: number) =>
    http.postLocalNode<{ image: string }>('/core/esim/captcha', { id }, siteTimeout);
export const loginEsim = (id: number, verifyCode: string) =>
    http.postLocalNode<Esim.Result>('/core/esim/login', { id, verifyCode }, siteTimeout);
export const refreshEsim = (id: number) =>
    http.postLocalNode<Esim.Result>('/core/esim/refresh', { id }, siteTimeout, { errorMessageMode: 'manual' });
