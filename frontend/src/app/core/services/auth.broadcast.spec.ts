import { TestBed } from '@angular/core/testing';
import { AuthBroadcastService } from './auth.broadcast';

describe('AuthBroadcastService', () => {
  let service: AuthBroadcastService;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [AuthBroadcastService]
    });
    service = TestBed.inject(AuthBroadcastService);
  });

  it('notifyLogout emite exclusivamente tipo LOGOUT sin transportar tokens', () => {
    const sentMessages: any[] = [];
    const mockChannel = {
      postMessage: jest.fn((msg: any) => sentMessages.push(msg)),
      close: jest.fn()
    };
    (service as any).channel = mockChannel;

    service.notifyLogout();

    expect(mockChannel.postMessage).toHaveBeenCalledWith({ type: 'LOGOUT' });
    expect(sentMessages[0].token).toBeUndefined();
    expect(sentMessages[0].access_token).toBeUndefined();
    expect(sentMessages[0].user).toBeUndefined();
  });

  it('notifySessionRevoked emite SESSION_REVOKED sin datos sensibles', () => {
    const sentMessages: any[] = [];
    const mockChannel = {
      postMessage: jest.fn((msg: any) => sentMessages.push(msg)),
      close: jest.fn()
    };
    (service as any).channel = mockChannel;

    service.notifySessionRevoked();

    expect(mockChannel.postMessage).toHaveBeenCalledWith({ type: 'SESSION_REVOKED' });
    expect(sentMessages[0].token).toBeUndefined();
  });
});
