-- Keep only digests of session secrets. A monotonic sequence orders logins
-- even when several devices sign in during the same second.
local p, op, name, id, key, generation, ttl = unpack(ARGV)
local call = redis.call
local sessions = p..'sessions:'..name
local prefix = p..'session:'
if op == 'logout' then
    call('ZREM',sessions,id)
    call('DEL',prefix..id)
    return 'ok'
end
if op ~= 'login' or call('HGET',p..'u:'..name,'key') ~= key then
    return '!Your access key changed. Log in again.'
end
-- Allocate the sequence before writing any session. Redis script
-- errors do not roll back commands that have already succeeded.
local sequence = call('INCR',p..'session-seq')
call('ZADD',sessions,sequence,id)
call('SET',prefix..id,name..':'..generation,'EX',ttl)
call('EXPIRE',sessions,ttl)
if call('ZCARD',sessions) > 8 then
    for _,old in ipairs(call('ZRANGE',sessions,0,-9)) do
        call('DEL',prefix..old)
        call('ZREM',sessions,old)
    end
end
return 'ok'
