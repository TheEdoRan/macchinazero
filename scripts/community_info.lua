-- Read a single community or the bounded proposals directory in one
-- snapshot. Cancellation or the last vote cannot split these reads.
local p, sub, cutoff = ARGV[1], ARGV[2], tonumber(ARGV[3])
local call = redis.call
local pending = p..'proposals'
local names = {sub}
if sub == '' then
    names = call('ZREVRANGEBYSCORE',pending,'+inf','('..cutoff,'LIMIT',0,100)
end
local rows = {}
for _,name in ipairs(names) do
    local opened = call('ZSCORE',p..'subs',name) or 0
    local started = tonumber(call('ZSCORE',pending,name) or 0)
    if opened ~= 0 or started > cutoff then
        rows[#rows+1] = {name,opened,started,call('HGET',p..'quorum',name) or 0,
            call('HGET',p..'proposal-versions',name) or 0,
            call('LRANGE',p..'founders:'..name,0,100)}
    end
end
return rows
